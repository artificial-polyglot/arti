package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/artificial-polyglot/arti/cmd/article/config"
)

// fakeAccess keeps applications and reusable policies as the Cloudflare API would.  Its list of
// applications leaves out their policies, as a real list may.
type fakeAccess struct {
	mu       sync.Mutex
	apps     map[string]map[string]any
	policies map[string]map[string]any
	writes   []string
	next     int
}

func newFakeAccess() *fakeAccess {
	return &fakeAccess{apps: map[string]map[string]any{}, policies: map[string]map[string]any{}}
}

func (f *fakeAccess) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	reply := func(result any) {
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "errors": []any{}, "result": result,
			"result_info": map[string]int{"total_pages": 1}})
	}
	path := strings.TrimPrefix(r.URL.Path, "/accounts/acct/")
	kind, id, _ := strings.Cut(strings.TrimPrefix(path, "access/"), "/")
	store := f.apps
	if kind == "policies" {
		store = f.policies
	}
	var body map[string]any
	if r.Body != nil {
		data, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(data, &body)
	}
	switch {
	case r.Method == "GET" && id == "":
		var items []any
		for _, v := range store {
			item := map[string]any{}
			for k, x := range v {
				if kind == "apps" && k == "policies" {
					continue
				}
				item[k] = x
			}
			items = append(items, item)
		}
		reply(items)
	case r.Method == "GET":
		reply(store[id])
	case r.Method == "POST":
		f.next++
		body["id"] = fmt.Sprintf("%s-%d", kind, f.next)
		store[body["id"].(string)] = body
		f.writes = append(f.writes, "create "+kind+" "+body["name"].(string))
		reply(body)
	case r.Method == "PUT":
		body["id"] = id
		store[id] = body
		f.writes = append(f.writes, "update "+kind+" "+body["name"].(string))
		reply(body)
	default:
		http.Error(w, "unexpected", 400)
	}
}

func accessTestConfig() *config.Config {
	cfg := &config.Config{}
	cfg.Operator.Cloudflare.AccountID = "acct"
	cfg.Operator.Access.Emails = []string{"op@example.org"}
	cfg.Customers = []config.Customer{
		{Customer: "dev", Hostnames: []string{"run.arti2.workers.dev", "view.arti2.workers.dev"},
			Access: config.Access{Emails: []string{"a@example.org"}}},
		{Customer: "qa", Hostnames: []string{"run.qa.arti2.dev", "view.qa.arti2.dev"},
			Access: config.Access{Emails: []string{"Q@Example.org", "op@example.org"}, EmailDomains: []string{"fcbh.org"}}},
	}
	return cfg
}

func withFakeAccess(t *testing.T) *fakeAccess {
	t.Setenv("CLOUDFLARE_ACCESS_TOKEN", "test-token")
	fake := newFakeAccess()
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	old := cloudflareAPI
	cloudflareAPI = server.URL
	t.Cleanup(func() { cloudflareAPI = old })
	return fake
}

func TestAccessPush(t *testing.T) {
	fake := withFakeAccess(t)
	cfg := accessTestConfig()

	if err := checkAccessCovers(cfg, []string{"run.arti2.workers.dev", "run.qa.arti2.dev"}); err == nil ||
		!strings.Contains(err.Error(), "no Access application protects run.qa.arti2.dev") {
		t.Errorf("deploy before access push: %v", err)
	}
	if err := applyAccess(cfg, cfg.Customers); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(fake.writes, ", "); got != "create policies arti-qa, create apps arti-qa" {
		t.Errorf("first push wrote %s", got)
	}
	var app map[string]any
	for _, a := range fake.apps {
		app = a
	}
	data, _ := json.Marshal(app)
	for _, want := range []string{`"uri":"run.qa.arti2.dev"`, `"uri":"view.qa.arti2.dev"`, `"type":"self_hosted"`, `"app_launcher_visible":false`, `"id":"policies-1"`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("application lacks %s: %s", want, data)
		}
	}
	var policy map[string]any
	for _, p := range fake.policies {
		policy = p
	}
	data, _ = json.Marshal(policy["include"])
	if string(data) != `[{"email":{"email":"op@example.org"}},{"email":{"email":"Q@Example.org"}},{"email_domain":{"domain":"fcbh.org"}}]` {
		t.Errorf("policy include: %s", data)
	}

	fake.writes = nil
	if err := applyAccess(cfg, cfg.Customers); err != nil {
		t.Fatal(err)
	}
	if len(fake.writes) > 0 {
		t.Errorf("a second push wrote %v", fake.writes)
	}
	if problems, notes, err := accessDrift(cfg); err != nil || len(problems) > 0 || len(notes) > 0 {
		t.Errorf("drift after push: %v %v %v", problems, notes, err)
	}
	if err := checkAccessCovers(cfg, []string{"run.arti2.workers.dev", "run.qa.arti2.dev", "view.qa.arti2.dev"}); err != nil {
		t.Errorf("deploy after access push: %v", err)
	}

	cfg.Customers[1].Access.Emails = append(cfg.Customers[1].Access.Emails, "new@example.org")
	if problems, _, _ := accessDrift(cfg); len(problems) != 1 || !strings.Contains(problems[0], "policy arti-qa differs") {
		t.Errorf("drift after adding a user: %v", problems)
	}
	if err := applyAccess(cfg, cfg.Customers); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(fake.writes, ", "); got != "update policies arti-qa" {
		t.Errorf("adding a user wrote %s", got)
	}
}

func TestAccessNotesAndCover(t *testing.T) {
	fake := withFakeAccess(t)
	fake.apps["hand"] = map[string]any{"id": "hand", "name": "qa by hand", "type": "self_hosted", "domain": "*.qa.arti2.dev",
		"destinations": []any{map[string]any{"type": "public", "uri": "*.qa.arti2.dev"}}}
	fake.apps["old"] = map[string]any{"id": "old", "name": "arti-gone", "type": "self_hosted", "domain": "run.gone.arti2.dev",
		"destinations": []any{map[string]any{"type": "public", "uri": "run.gone.arti2.dev/admin"}}}
	cfg := accessTestConfig()
	if err := checkAccessCovers(cfg, []string{"run.qa.arti2.dev"}); err != nil {
		t.Errorf("a wildcard application covers run.qa.arti2.dev: %v", err)
	}
	if err := checkAccessCovers(cfg, []string{"run.gone.arti2.dev"}); err == nil {
		t.Error("an application on one path counted as covering the whole host")
	}
	_, notes, err := accessDrift(cfg)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(notes, "\n")
	for _, want := range []string{`"qa by hand" also covers run.qa.arti2.dev`, "arti-gone belongs to no customer file"} {
		if !strings.Contains(got, want) {
			t.Errorf("notes lack %q: %s", want, got)
		}
	}
}
