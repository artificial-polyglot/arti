package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/artificial-polyglot/arti/cmd/article/config"
)

// configPush writes the KV records (SPEC.md O1) and deletes managed keys no file produces any
// more, such as a removed customer's.
func configPush(opt options) error {
	cfg, err := loadChecked(opt)
	if err != nil {
		return err
	}
	commit, err := cfg.Head()
	if err != nil {
		return err
	}
	if opt.dirty {
		commit += "-dirty"
	}
	records, err := cfg.Records(commit)
	if err != nil {
		return err
	}
	current, err := kvKeys(cfg)
	if err != nil {
		return err
	}
	var put []map[string]string
	for _, key := range sortedKeys(records) {
		put = append(put, map[string]string{"key": key, "value": records[key]})
	}
	if err := kvBulk(cfg, "put", put); err != nil {
		return err
	}
	var stale []string
	for _, key := range current {
		if _, ok := records[key]; !ok && config.IsManagedKey(key) {
			stale = append(stale, key)
		}
	}
	if len(stale) > 0 {
		if err := kvBulk(cfg, "delete", stale); err != nil {
			return err
		}
		fmt.Println("deleted:", strings.Join(stale, ", "))
	}
	fmt.Printf("pushed %d keys from arti_config %s\n", len(records), commit)
	return nil
}

// kvDrift compares the KV namespace with what config push would write, ignoring config_commit.
func kvDrift(cfg *config.Config) ([]string, error) {
	records, err := cfg.Records("")
	if err != nil {
		return nil, err
	}
	current, err := kvKeys(cfg)
	if err != nil {
		return nil, err
	}
	var drift []string
	for _, key := range sortedKeys(records) {
		if !slices.Contains(current, key) {
			drift = append(drift, "KV has no "+key)
			continue
		}
		value, err := wrangler(cfg, cfg.Dir, nil, true, "kv", "key", "get", key,
			"--namespace-id", cfg.Operator.Cloudflare.KVNamespaceID, "--remote", "--text")
		if err != nil {
			return nil, err
		}
		if !sameRecord(key, value, records[key]) {
			drift = append(drift, "KV "+key+" differs from the files")
		}
	}
	for _, key := range current {
		if _, ok := records[key]; !ok && config.IsManagedKey(key) {
			drift = append(drift, "KV has "+key+", which no file produces")
		}
	}
	return drift, nil
}

// sameRecord compares two values of key, ignoring the operator record's config_commit.
func sameRecord(key, a, b string) bool {
	if key != "operator" {
		return strings.TrimSpace(a) == strings.TrimSpace(b)
	}
	var ma, mb map[string]any
	if json.Unmarshal([]byte(a), &ma) != nil || json.Unmarshal([]byte(b), &mb) != nil {
		return false
	}
	delete(ma, "config_commit")
	delete(mb, "config_commit")
	ja, _ := json.Marshal(ma)
	jb, _ := json.Marshal(mb)
	return string(ja) == string(jb)
}

func kvKeys(cfg *config.Config) ([]string, error) {
	out, err := wrangler(cfg, cfg.Dir, nil, true, "kv", "key", "list",
		"--namespace-id", cfg.Operator.Cloudflare.KVNamespaceID, "--remote")
	if err != nil {
		return nil, err
	}
	var keys []struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal([]byte(out), &keys); err != nil {
		return nil, fmt.Errorf("wrangler kv key list gave no JSON: %w", err)
	}
	var names []string
	for _, k := range keys {
		names = append(names, k.Name)
	}
	return names, nil
}

// kvBulk runs wrangler kv bulk put or delete with a JSON file.  The values are not secret.
func kvBulk(cfg *config.Config, action string, items any) error {
	dir, err := os.MkdirTemp("", "article-kv-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, action+".json")
	data, _ := json.Marshal(items)
	if err := os.WriteFile(file, data, 0o600); err != nil {
		return err
	}
	args := []string{"kv", "bulk", action, file, "--namespace-id", cfg.Operator.Cloudflare.KVNamespaceID, "--remote"}
	if action == "delete" {
		args = append(args, "--force")
	}
	_, err = wrangler(cfg, cfg.Dir, nil, false, args...)
	return err
}

func configGet(opt options, path string) error {
	cfg, err := loadConfig(opt)
	if err != nil {
		return err
	}
	value, err := cfg.Get(path)
	if err != nil {
		return err
	}
	fmt.Println(value)
	return nil
}

// loadChecked loads the configuration for a push: it must pass Check and, unless --dirty, be
// committed.
func loadChecked(opt options) (*config.Config, error) {
	cfg, err := loadConfig(opt)
	if err != nil {
		return nil, err
	}
	if problems := cfg.Check(); len(problems) > 0 {
		return nil, errors.New("the configuration has problems; run article config check:\n  " + strings.Join(problems, "\n  "))
	}
	dirty, err := cfg.Uncommitted()
	if err != nil {
		return nil, err
	}
	if len(dirty) > 0 && !opt.dirty {
		return nil, fmt.Errorf("arti_config has uncommitted changes (%s); commit them, or give --dirty", strings.Join(dirty, ", "))
	}
	return cfg, nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
