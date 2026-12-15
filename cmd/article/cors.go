package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/artificial-polyglot/arti/cmd/article/config"
)

// The run page uploads each file straight to the customer's input bucket with a presigned URL
// (SPEC.md 3.14), which a browser does only if the bucket's CORS rule allows the page's origin.
// The rule is made by hand in the R2 dashboard (SPEC.md 2.5): neither the R2 key nor the
// Cloudflare token may change a bucket's settings.  config check sends the browser's preflight
// request for each run hostname, which needs no credential, and prints the rule to paste when one
// is refused.

// corsPreflight is the preflight request, replaced in tests.
var corsPreflight = func(url, origin string) (*http.Response, error) {
	req, err := http.NewRequest(http.MethodOptions, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Origin", origin)
	req.Header.Set("Access-Control-Request-Method", "PUT")
	req.Header.Set("Access-Control-Request-Headers", "content-type")
	return (&http.Client{Timeout: 20 * time.Second}).Do(req)
}

// corsRule is one entry of an R2 bucket's CORS policy, as the dashboard takes it.
type corsRule struct {
	AllowedOrigins []string `json:"AllowedOrigins"`
	AllowedMethods []string `json:"AllowedMethods"`
	AllowedHeaders []string `json:"AllowedHeaders"`
	MaxAgeSeconds  int      `json:"MaxAgeSeconds"`
}

// inputOrigins maps each input bucket to the origins of the run pages that upload to it.  Input
// buckets may be shared, so one bucket can have several customers' pages.
func inputOrigins(cfg *config.Config) map[string][]string {
	out := map[string][]string{}
	for _, c := range cfg.Customers {
		for _, h := range c.Hostnames {
			if config.HostWorker(h) == "run" {
				origin := "https://" + strings.ToLower(h)
				if !slices.Contains(out[c.Buckets.Input], origin) {
					out[c.Buckets.Input] = append(out[c.Buckets.Input], origin)
				}
			}
		}
	}
	for b := range out {
		slices.Sort(out[b])
	}
	return out
}

// corsDrift returns a problem for each input bucket whose CORS rule refuses a run page's upload.
func corsDrift(cfg *config.Config) []string {
	endpoint := strings.TrimRight(cfg.Operator.Storage.Endpoint, "/")
	if endpoint == "" {
		return nil // reported by Check
	}
	origins := inputOrigins(cfg)
	buckets := make([]string, 0, len(origins))
	for b := range origins {
		buckets = append(buckets, b)
	}
	slices.Sort(buckets)
	var problems []string
	for _, b := range buckets {
		var refused []string
		for _, origin := range origins[b] {
			ok, err := corsAllows(endpoint+"/"+b+"/cors-check", origin)
			if err != nil {
				problems = append(problems, fmt.Sprintf("could not check the CORS rule of bucket %s: %v", b, err))
				refused = nil
				break
			}
			if !ok {
				refused = append(refused, origin)
			}
		}
		if len(refused) > 0 {
			rule, _ := json.Marshal([]corsRule{{AllowedOrigins: origins[b], AllowedMethods: []string{"PUT"},
				AllowedHeaders: []string{"content-type"}, MaxAgeSeconds: 3600}})
			problems = append(problems, fmt.Sprintf("bucket %s does not allow uploads from %s; in the R2 dashboard, "+
				"bucket %s, Settings, CORS Policy, add: %s", b, strings.Join(refused, ", "), b, rule))
		}
	}
	return problems
}

// corsAllows reports whether the bucket answers a PUT preflight from origin with permission.
func corsAllows(url, origin string) (bool, error) {
	resp, err := corsPreflight(url, origin)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return false, nil
	}
	allowOrigin := resp.Header.Get("Access-Control-Allow-Origin")
	if allowOrigin != "*" && !strings.EqualFold(allowOrigin, origin) {
		return false, nil
	}
	methods := strings.ToUpper(resp.Header.Get("Access-Control-Allow-Methods"))
	return methods == "" || strings.Contains(methods, "PUT") || methods == "*", nil
}
