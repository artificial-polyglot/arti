package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const exampleDir = "../../../config.example"

// config.example must always load and pass Check: it documents every field (SPEC.md 2.1).
func TestExampleIsValid(t *testing.T) {
	cfg, err := Load(exampleDir)
	if err != nil {
		t.Fatal(err)
	}
	if problems := cfg.Check(); len(problems) > 0 {
		t.Errorf("config.example has problems:\n%s", strings.Join(problems, "\n"))
	}
	if len(cfg.Customers) != 1 || cfg.Customers[0].Customer != "dev" {
		t.Errorf("customers = %+v, want dev only", cfg.Customers)
	}
}

// copyExample copies config.example to a temporary folder for a test to change.
func copyExample(t *testing.T) string {
	dir := t.TempDir()
	for _, f := range []string{"operator.yaml", "customers/dev.yaml"} {
		data, err := os.ReadFile(filepath.Join(exampleDir, f))
		if err != nil {
			t.Fatal(err)
		}
		_ = os.MkdirAll(filepath.Dir(filepath.Join(dir, f)), 0o755)
		if err := os.WriteFile(filepath.Join(dir, f), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func edit(t *testing.T, path, old, new string) {
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), old) {
		t.Fatalf("%s has no %q", path, old)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(data), old, new, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestMisspeltFieldIsAnError(t *testing.T) {
	dir := copyExample(t)
	edit(t, filepath.Join(dir, "operator.yaml"), "build_topic:", "build_topc:")
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "build_topc") {
		t.Errorf("Load error = %v, want one naming build_topc", err)
	}
}

func TestCheckFindsProblems(t *testing.T) {
	dir := copyExample(t)
	edit(t, filepath.Join(dir, "customers/dev.yaml"), "customer: dev", "customer: acme")
	edit(t, filepath.Join(dir, "operator.yaml"), "timeout_minutes: 1000", "timeout_minutes: 0")
	second := filepath.Join(dir, "customers/test2.yaml")
	data, _ := os.ReadFile(filepath.Join(dir, "customers/dev.yaml"))
	_ = os.WriteFile(second, []byte(strings.Replace(string(data), "customer: acme", "customer: test2", 1)), 0o644)
	cfg, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(cfg.Check(), "\n")
	for _, want := range []string{
		`dev.yaml: customer is "acme"`,
		"timeout_minutes must be more than 0",
		"bucket arti-input is in both dev.yaml and test2.yaml",
		"hostname run.arti2.workers.dev is in both",
		"RunPod endpoint gb0sb7j7fauouy is in both",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("problems lack %q; got:\n%s", want, got)
		}
	}
}

func TestSetImageKeepsLayout(t *testing.T) {
	dir := copyExample(t)
	path := filepath.Join(dir, "operator.yaml")
	before, _ := os.ReadFile(path)
	if err := SetImage(path, "v9.8.7"); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(path)
	want := strings.Replace(string(before), "image: v0.1.160 ", "image: v9.8.7 ", 1)
	if string(after) != want {
		t.Errorf("SetImage changed more than the tag:\n%s", after)
	}
	cfg, err := Load(dir)
	if err != nil || cfg.Operator.Docker.Image != "v9.8.7" {
		t.Errorf("image = %q, err %v", cfg.Operator.Docker.Image, err)
	}
}

func TestFindDir(t *testing.T) {
	t.Setenv(EnvConfigDir, exampleDir)
	dir, err := FindDir("")
	if err != nil || !strings.HasSuffix(dir, "config.example") {
		t.Errorf("FindDir from the environment = %q, %v", dir, err)
	}
	if _, err := FindDir(t.TempDir()); err == nil || !strings.Contains(err.Error(), "config.example") {
		t.Errorf("FindDir of an empty folder: err = %v, want advice to copy config.example", err)
	}
}
