package main

import (
	"strings"
	"testing"

	"github.com/artificial-polyglot/arti/cmd/article/config"
)

func TestWorkerToml(t *testing.T) {
	cfg := &config.Config{Operator: config.Operator{Cloudflare: config.Cloudflare{AccountID: "acct", KVNamespaceID: "kvid"}}}
	got := workerToml(cfg, workers[0], []string{"view.acme.example.org", "view.arti2.workers.dev"}, "abc1234")
	for _, want := range []string{
		`name = "view"`, `main = "viewer.js"`, `account_id = "acct"`, "workers_dev = true", "preview_urls = false",
		`{ pattern = "view.acme.example.org", custom_domain = true }`, `binding = "ARTI_CONFIG"`, `id = "kvid"`, "arti_config abc1234",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("toml lacks %q:\n%s", want, got)
		}
	}
	for _, never := range []string{"r2_buckets", "arti-input", "SECRET"} {
		if strings.Contains(got, never) {
			t.Errorf("toml has %q:\n%s", never, got)
		}
	}
}
