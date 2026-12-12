package main

import (
	"strings"
	"testing"

	"github.com/artificial-polyglot/arti/cmd/article/config"
)

func TestWorkerToml(t *testing.T) {
	cfg := &config.Config{Operator: config.Operator{Cloudflare: config.Cloudflare{AccountID: "acct", KVNamespaceID: "kvid"}}}
	view, _ := selectWorkers([]string{"view"})
	got := workerToml(cfg, view[0], []string{"view.acme.example.org", "view.arti2.workers.dev"}, "abc1234")
	for _, want := range []string{
		`name = "view"`, `main = "viewer.js"`, `account_id = "acct"`, "workers_dev = true", "preview_urls = false",
		`{ pattern = "view.acme.example.org", custom_domain = true }`, `binding = "ARTI_CONFIG"`, `id = "kvid"`, "arti_config abc1234",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("toml lacks %q:\n%s", want, got)
		}
	}
	for _, never := range []string{"r2_buckets", "arti-input", "SECRET", "[assets]"} {
		if strings.Contains(got, never) {
			t.Errorf("toml has %q:\n%s", never, got)
		}
	}
	run, _ := selectWorkers([]string{"run"})
	got = workerToml(cfg, run[0], []string{"run.arti2.workers.dev"}, "abc1234")
	for _, want := range []string{`name = "run"`, `main = "runner.js"`, "[assets]", `directory = "./public"`, `binding = "ASSETS"`, `binding = "ARTI_CONFIG"`} {
		if !strings.Contains(got, want) {
			t.Errorf("run toml lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "r2_buckets") {
		t.Errorf("run toml has R2 bindings:\n%s", got)
	}
}
