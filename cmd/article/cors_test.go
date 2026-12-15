package main

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/artificial-polyglot/arti/cmd/article/config"
)

// TestCorsDrift: a shared input bucket must allow both customers' run pages; the problem names
// the refused origin and gives the whole rule to paste.
func TestCorsDrift(t *testing.T) {
	cfg := &config.Config{}
	cfg.Operator.Storage.Endpoint = "https://acct.r2.example/"
	cfg.Customers = []config.Customer{
		{Customer: "qa", Hostnames: []string{"run.qa.arti2.dev", "view.qa.arti2.dev"}, Buckets: config.Buckets{Input: "in-shared"}},
		{Customer: "obt", Hostnames: []string{"run.obt.arti2.dev"}, Buckets: config.Buckets{Input: "in-shared"}},
		{Customer: "dev", Hostnames: []string{"run.arti2.workers.dev"}, Buckets: config.Buckets{Input: "in-dev"}},
	}
	allowed := map[string]bool{"https://run.qa.arti2.dev": true, "https://run.arti2.workers.dev": true}
	var seen []string
	old := corsPreflight
	corsPreflight = func(url, origin string) (*http.Response, error) {
		seen = append(seen, url+" "+origin)
		resp := &http.Response{StatusCode: 403, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}
		if allowed[origin] {
			resp.StatusCode = 200
			resp.Header.Set("Access-Control-Allow-Origin", origin)
			resp.Header.Set("Access-Control-Allow-Methods", "PUT")
		}
		return resp, nil
	}
	t.Cleanup(func() { corsPreflight = old })

	problems := corsDrift(cfg)
	if len(seen) != 3 {
		t.Errorf("preflights %q; want one per run hostname", seen)
	}
	if len(problems) != 1 {
		t.Fatalf("problems %q; want one, for in-shared", problems)
	}
	p := problems[0]
	for _, want := range []string{"bucket in-shared", "from https://run.obt.arti2.dev;",
		`"AllowedOrigins":["https://run.obt.arti2.dev","https://run.qa.arti2.dev"]`, `"AllowedMethods":["PUT"]`} {
		if !strings.Contains(p, want) {
			t.Errorf("problem %q lacks %q", p, want)
		}
	}

	allowed["https://run.obt.arti2.dev"] = true
	if problems := corsDrift(cfg); len(problems) != 0 {
		t.Errorf("all allowed, but problems %q", problems)
	}
}
