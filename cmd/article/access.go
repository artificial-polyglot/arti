package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/artificial-polyglot/arti/cmd/article/config"
	"github.com/artificial-polyglot/arti/utility/secret"
)

// Cloudflare Access (SPEC.md 3.5, O7).  For each customer article keeps one reusable Access
// policy and one self-hosted Access application, both named arti-<customer>.  The policy allows
// the operator's emails and the customer's emails and email domains; the application covers the
// customer's custom-domain hostnames and uses only that policy.  workers.dev hostnames are left
// out: the Worker's own workers.dev Access setting protects them, as it did before access push.
// Nothing is ever deleted: an application article no longer needs, or one made by hand that
// covers the same hostnames, is reported for the operator to remove in the dashboard.

// cloudflareAPI is a variable so the tests can point it at a fake.
var cloudflareAPI = "https://api.cloudflare.com/client/v4"

const accessPrefix = "arti-"

type accessDestination struct {
	Type string `json:"type"`
	URI  string `json:"uri,omitempty"`
}

type accessPolicyRef struct {
	ID         string `json:"id"`
	Precedence int    `json:"precedence,omitempty"`
}

type accessApp struct {
	ID                 string              `json:"id,omitempty"`
	Name               string              `json:"name"`
	Type               string              `json:"type"`
	Domain             string              `json:"domain"`
	Destinations       []accessDestination `json:"destinations"`
	SelfHostedDomains  []string            `json:"self_hosted_domains,omitempty"`
	SessionDuration    string              `json:"session_duration,omitempty"`
	AppLauncherVisible bool                `json:"app_launcher_visible"`
	Policies           []accessPolicyRef   `json:"policies"`
}

type accessPolicy struct {
	ID       string            `json:"id,omitempty"`
	Name     string            `json:"name"`
	Decision string            `json:"decision"`
	Include  []json.RawMessage `json:"include"`
	Exclude  []json.RawMessage `json:"exclude"`
	Require  []json.RawMessage `json:"require"`
}

type cloudflareClient struct {
	token, account string
	http           *http.Client
}

// newCloudflareClient uses CLOUDFLARE_ACCESS_TOKEN, an account token with only
// "Access: Apps and Policies Edit", or else CLOUDFLARE_API_TOKEN if that one is given the
// permission too.
func newCloudflareClient(cfg *config.Config) (cloudflareClient, error) {
	token := secret.Get("CLOUDFLARE_ACCESS_TOKEN")
	if token == "" {
		token = secret.Get("CLOUDFLARE_API_TOKEN")
	}
	if token == "" {
		return cloudflareClient{}, errors.New("CLOUDFLARE_ACCESS_TOKEN is not in the credential store; set it with article secret set CLOUDFLARE_ACCESS_TOKEN")
	}
	return cloudflareClient{token: token, account: cfg.Operator.Cloudflare.AccountID, http: &http.Client{Timeout: 60 * time.Second}}, nil
}

// call sends one request to the account's API and decodes the envelope's result into out.
func (c cloudflareClient) call(method, path string, body, out any) (int, error) {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, cloudflareAPI+"/accounts/"+c.account+"/"+path, reader)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	reply, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	var env struct {
		Success bool `json:"success"`
		Errors  []struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"errors"`
		Result     json.RawMessage `json:"result"`
		ResultInfo struct {
			TotalPages int `json:"total_pages"`
		} `json:"result_info"`
	}
	if err := json.Unmarshal(reply, &env); err != nil || !env.Success || resp.StatusCode/100 != 2 {
		var msgs []string
		for _, e := range env.Errors {
			if strings.TrimSpace(e.Message) != "" {
				msgs = append(msgs, fmt.Sprintf("%s (%d)", e.Message, e.Code))
			}
		}
		if len(msgs) == 0 {
			msgs = append(msgs, strings.TrimSpace(string(reply[:min(len(reply), 500)])))
		}
		reason := strings.Join(msgs, "; ")
		if resp.StatusCode == http.StatusForbidden && slices.ContainsFunc(env.Errors, func(e struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		}) bool {
			return e.Code == 10000 || e.Code == 1010
		}) {
			reason += `; the token in CLOUDFLARE_ACCESS_TOKEN (or CLOUDFLARE_API_TOKEN) needs the account permission "Access: Apps and Policies Edit"`
		}
		return 0, fmt.Errorf("Cloudflare %s %s: %s: %s", method, path, resp.Status, reason)
	}
	if out != nil && len(env.Result) > 0 && string(env.Result) != "null" {
		if err := json.Unmarshal(env.Result, out); err != nil {
			return 0, fmt.Errorf("Cloudflare %s %s: %w", method, path, err)
		}
	}
	return env.ResultInfo.TotalPages, nil
}

// list reads every page of a list.
func list[T any](c cloudflareClient, path string) ([]T, error) {
	var all []T
	for page := 1; ; page++ {
		var items []T
		pages, err := c.call("GET", fmt.Sprintf("%s?page=%d&per_page=100", path, page), nil, &items)
		if err != nil {
			return nil, err
		}
		all = append(all, items...)
		if page >= pages || len(items) == 0 {
			return all, nil
		}
	}
}

// accessState is what Access holds: every application and every reusable policy.
type accessState struct {
	apps     []accessApp
	policies []accessPolicy
}

func readAccess(c cloudflareClient) (accessState, error) {
	apps, err := list[accessApp](c, "access/apps")
	if err != nil {
		return accessState{}, err
	}
	// A list may leave out an application's policies, so article's own are read one by one.
	for i, a := range apps {
		if strings.HasPrefix(a.Name, accessPrefix) {
			if _, err := c.call("GET", "access/apps/"+a.ID, nil, &apps[i]); err != nil {
				return accessState{}, err
			}
		}
	}
	policies, err := list[accessPolicy](c, "access/policies")
	if err != nil {
		return accessState{}, err
	}
	return accessState{apps: apps, policies: policies}, nil
}

func (s accessState) app(name string) *accessApp {
	i := slices.IndexFunc(s.apps, func(a accessApp) bool { return a.Name == name })
	if i < 0 {
		return nil
	}
	return &s.apps[i]
}

func (s accessState) policy(name string) *accessPolicy {
	i := slices.IndexFunc(s.policies, func(p accessPolicy) bool { return p.Name == name })
	if i < 0 {
		return nil
	}
	return &s.policies[i]
}

// customHosts are a customer's hostnames that Access applications protect: all but workers.dev.
func customHosts(c config.Customer) []string {
	var hosts []string
	for _, h := range c.Hostnames {
		if !config.IsWorkersDev(h) {
			hosts = append(hosts, h)
		}
	}
	return hosts
}

// accessRules are the policy's include rules for a customer, as normalized strings
// ("email:a@b.org", "email_domain:b.org"): the operator's emails, then the customer's.
func accessRules(cfg *config.Config, c config.Customer) []string {
	var rules []string
	add := func(rule string) {
		if !slices.ContainsFunc(rules, func(r string) bool { return strings.EqualFold(r, rule) }) {
			rules = append(rules, rule)
		}
	}
	for _, e := range cfg.Operator.Access.Emails {
		add("email:" + e)
	}
	for _, e := range c.Access.Emails {
		add("email:" + e)
	}
	for _, d := range c.Access.EmailDomains {
		add("email_domain:" + d)
	}
	return rules
}

// ruleJSON turns a normalized rule into Cloudflare's form.
func ruleJSON(rule string) json.RawMessage {
	kind, value, _ := strings.Cut(rule, ":")
	var v any
	switch kind {
	case "email":
		v = map[string]any{"email": map[string]string{"email": value}}
	case "email_domain":
		v = map[string]any{"email_domain": map[string]string{"domain": value}}
	}
	data, _ := json.Marshal(v)
	return data
}

// normalizeRules turns Cloudflare's rules into the normalized strings, sorted; a rule article
// doesn't write becomes "other:" and its JSON.
func normalizeRules(raw []json.RawMessage) []string {
	var out []string
	for _, r := range raw {
		var m map[string]map[string]any
		if json.Unmarshal(r, &m) == nil {
			if e, ok := m["email"]["email"].(string); ok && len(m) == 1 {
				out = append(out, "email:"+strings.ToLower(e))
				continue
			}
			if d, ok := m["email_domain"]["domain"].(string); ok && len(m) == 1 {
				out = append(out, "email_domain:"+strings.ToLower(d))
				continue
			}
		}
		out = append(out, "other:"+string(r))
	}
	slices.Sort(out)
	return out
}

func lowerSorted(rules []string) []string {
	out := make([]string, len(rules))
	for i, r := range rules {
		out[i] = strings.ToLower(r)
	}
	slices.Sort(out)
	return out
}

func wantPolicy(cfg *config.Config, c config.Customer) accessPolicy {
	p := accessPolicy{Name: accessPrefix + c.Customer, Decision: "allow", Exclude: []json.RawMessage{}, Require: []json.RawMessage{}}
	for _, r := range accessRules(cfg, c) {
		p.Include = append(p.Include, ruleJSON(r))
	}
	return p
}

func wantApp(c config.Customer, policyID string) accessApp {
	hosts := customHosts(c)
	a := accessApp{
		Name:            accessPrefix + c.Customer,
		Type:            "self_hosted",
		Domain:          hosts[0],
		SessionDuration: "24h",
		Policies:        []accessPolicyRef{{ID: policyID, Precedence: 1}},
	}
	for _, h := range hosts {
		a.Destinations = append(a.Destinations, accessDestination{Type: "public", URI: h})
	}
	return a
}

// appHosts are the hostnames an application covers whole (no path), as the API gives them.
func appHosts(a accessApp) []string {
	var hosts []string
	add := func(uri string) {
		host, path, _ := strings.Cut(uri, "/")
		if path != "" && path != "*" {
			return // covers only part of the host
		}
		if host != "" && !slices.Contains(hosts, strings.ToLower(host)) {
			hosts = append(hosts, strings.ToLower(host))
		}
	}
	if len(a.Destinations) > 0 {
		for _, d := range a.Destinations {
			if d.Type == "public" {
				add(d.URI)
			}
		}
	} else {
		add(a.Domain)
		for _, d := range a.SelfHostedDomains {
			add(d)
		}
	}
	slices.Sort(hosts)
	return hosts
}

// covers says whether pattern (a hostname, or *.suffix) matches host.
func covers(pattern, host string) bool {
	if suffix, ok := strings.CutPrefix(pattern, "*."); ok {
		return strings.HasSuffix(host, "."+suffix)
	}
	return pattern == host
}

// coveringApps names the applications, other than skip, that protect host whole.
func (s accessState) coveringApps(host, skip string) []string {
	var names []string
	for _, a := range s.apps {
		if a.Name == skip {
			continue
		}
		if slices.ContainsFunc(appHosts(a), func(p string) bool { return covers(p, strings.ToLower(host)) }) {
			names = append(names, a.Name)
		}
	}
	return names
}

// accessCustomers are the customers access push and its drift look at: --customer's, or all.
func accessCustomers(cfg *config.Config, only string) ([]config.Customer, error) {
	if only == "" {
		return cfg.Customers, nil
	}
	i := slices.IndexFunc(cfg.Customers, func(c config.Customer) bool { return c.Customer == only })
	if i < 0 {
		return nil, fmt.Errorf("no customer %s", only)
	}
	return []config.Customer{cfg.Customers[i]}, nil
}

// accessPush creates or updates each customer's policy and application.
func accessPush(opt options) error {
	cfg, err := loadChecked(opt)
	if err != nil {
		return err
	}
	customers, err := accessCustomers(cfg, opt.customer)
	if err != nil {
		return err
	}
	return applyAccess(cfg, customers)
}

// applyAccess is access push for the customers given.
func applyAccess(cfg *config.Config, customers []config.Customer) error {
	client, err := newCloudflareClient(cfg)
	if err != nil {
		return err
	}
	state, err := readAccess(client)
	if err != nil {
		return err
	}
	for _, c := range customers {
		if len(customHosts(c)) == 0 {
			fmt.Printf("%s: only workers.dev hostnames, which the Workers' own Access setting protects; nothing to do\n", c.Customer)
			continue
		}
		if len(accessRules(cfg, c)) == 0 {
			return fmt.Errorf("%s: no one could sign in: give access.emails or access.email_domains (or operator.yaml access.emails)", c.Customer)
		}
		want := wantPolicy(cfg, c)
		policyID := ""
		switch have := state.policy(want.Name); {
		case have == nil:
			var made accessPolicy
			if _, err := client.call("POST", "access/policies", want, &made); err != nil {
				return err
			}
			policyID = made.ID
			fmt.Printf("%s: created policy %s\n", c.Customer, want.Name)
		case !slices.Equal(normalizeRules(have.Include), lowerSorted(accessRules(cfg, c))) || have.Decision != "allow" ||
			len(have.Exclude) > 0 || len(have.Require) > 0:
			if _, err := client.call("PUT", "access/policies/"+have.ID, want, nil); err != nil {
				return err
			}
			policyID = have.ID
			fmt.Printf("%s: updated policy %s\n", c.Customer, want.Name)
		default:
			policyID = have.ID
			fmt.Printf("%s: policy %s unchanged\n", c.Customer, want.Name)
		}
		wantA := wantApp(c, policyID)
		switch have := state.app(wantA.Name); {
		case have == nil:
			if _, err := client.call("POST", "access/apps", wantA, nil); err != nil {
				return err
			}
			fmt.Printf("%s: created application %s for %s\n", c.Customer, wantA.Name, strings.Join(customHosts(c), ", "))
		case appDiffers(*have, wantA):
			if _, err := client.call("PUT", "access/apps/"+have.ID, wantA, nil); err != nil {
				return err
			}
			fmt.Printf("%s: updated application %s for %s\n", c.Customer, wantA.Name, strings.Join(customHosts(c), ", "))
		default:
			fmt.Printf("%s: application %s unchanged\n", c.Customer, wantA.Name)
		}
	}
	for _, note := range accessNotes(cfg, state) {
		fmt.Println("note:", note)
	}
	return nil
}

// appDiffers compares what article sets on an application.
func appDiffers(have, want accessApp) bool {
	ids := func(refs []accessPolicyRef) []string {
		var out []string
		for _, r := range refs {
			out = append(out, r.ID)
		}
		return out
	}
	return have.Type != want.Type || !slices.Equal(appHosts(have), appHosts(want)) ||
		!slices.Equal(ids(have.Policies), ids(want.Policies)) || have.AppLauncherVisible
}

// accessNotes reports what access push leaves alone: other applications on a customer's
// hostnames, and arti- applications and policies no customer file produces.
func accessNotes(cfg *config.Config, state accessState) []string {
	var notes []string
	for _, c := range cfg.Customers {
		for _, h := range customHosts(c) {
			for _, other := range state.coveringApps(h, accessPrefix+c.Customer) {
				notes = append(notes, fmt.Sprintf("Access application %q also covers %s; if it was made by hand, delete it in the Zero Trust dashboard so only %s%s decides", other, h, accessPrefix, c.Customer))
			}
		}
	}
	known := func(name string) bool {
		return slices.ContainsFunc(cfg.Customers, func(c config.Customer) bool { return accessPrefix+c.Customer == name })
	}
	for _, a := range state.apps {
		if strings.HasPrefix(a.Name, accessPrefix) && !known(a.Name) {
			notes = append(notes, fmt.Sprintf("Access application %s belongs to no customer file; delete it in the dashboard once its hostnames are no longer deployed", a.Name))
		}
	}
	for _, p := range state.policies {
		if strings.HasPrefix(p.Name, accessPrefix) && !known(p.Name) {
			notes = append(notes, fmt.Sprintf("Access policy %s belongs to no customer file; delete it in the dashboard", p.Name))
		}
	}
	return notes
}

// accessDrift compares Access with what access push would write (config check).
func accessDrift(cfg *config.Config) (problems, notes []string, err error) {
	client, err := newCloudflareClient(cfg)
	if err != nil {
		return nil, nil, err
	}
	state, err := readAccess(client)
	if err != nil {
		return nil, nil, err
	}
	for _, c := range cfg.Customers {
		if len(customHosts(c)) == 0 {
			continue
		}
		name := accessPrefix + c.Customer
		p := state.policy(name)
		if p == nil {
			problems = append(problems, "Access has no policy "+name+"; run article access push")
		} else if !slices.Equal(normalizeRules(p.Include), lowerSorted(accessRules(cfg, c))) || p.Decision != "allow" ||
			len(p.Exclude) > 0 || len(p.Require) > 0 {
			problems = append(problems, "Access policy "+name+" differs from the files (who may sign in)")
		}
		a := state.app(name)
		switch {
		case a == nil:
			problems = append(problems, "Access has no application "+name+"; run article access push")
		case p != nil && appDiffers(*a, wantApp(c, p.ID)):
			problems = append(problems, "Access application "+name+" differs from the files (hostnames or policy)")
		}
	}
	return problems, accessNotes(cfg, state), nil
}

// checkAccessCovers refuses to deploy a Worker onto a custom hostname that no Access application
// protects, so a new customer's pages are never public, even for a moment.
func checkAccessCovers(cfg *config.Config, hosts []string) error {
	var custom []string
	for _, h := range hosts {
		if !config.IsWorkersDev(h) {
			custom = append(custom, h)
		}
	}
	if len(custom) == 0 {
		return nil
	}
	client, err := newCloudflareClient(cfg)
	if err != nil {
		return err
	}
	state, err := readAccess(client)
	if err != nil {
		return fmt.Errorf("could not check that Access protects %s: %w", strings.Join(custom, ", "), err)
	}
	var open []string
	for _, h := range custom {
		if len(state.coveringApps(h, "")) == 0 {
			open = append(open, h)
		}
	}
	if len(open) > 0 {
		return fmt.Errorf("no Access application protects %s; run article access push first", strings.Join(open, ", "))
	}
	return nil
}
