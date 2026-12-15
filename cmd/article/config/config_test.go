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
		"bucket arti-output is dev.yaml's output bucket and test2.yaml's output bucket",
		"hostname run.arti2.workers.dev is in both",
		"RunPod endpoint gb0sb7j7fauouy is in both",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("problems lack %q; got:\n%s", want, got)
		}
	}
}

// Input and models buckets may be shared; an output bucket may not be, in any role.
func TestSharedBuckets(t *testing.T) {
	dir := copyExample(t)
	data, _ := os.ReadFile(filepath.Join(dir, "customers/dev.yaml"))
	second := strings.Replace(string(data), "customer: dev", "customer: obt", 1)
	second = strings.Replace(second, "output: arti-output", "output: arti-obt-output", 1)
	second = strings.Replace(second, "run.arti2.workers.dev, view.arti2.workers.dev", "run.obt.example.org, view.obt.example.org", 1)
	second = strings.Replace(second, "gb0sb7j7fauouy", "otherendpoint", 1)
	second = strings.Replace(second, "environment: main", "environment: obt", 1)
	_ = os.WriteFile(filepath.Join(dir, "customers/obt.yaml"), []byte(second), 0o644)
	cfg, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Check(); len(got) > 0 {
		t.Errorf("sharing input and models buckets: problems %v, want none", got)
	}
	_ = os.WriteFile(filepath.Join(dir, "customers/obt.yaml"), []byte(strings.Replace(second, "models: arti-models", "models: arti-output", 1)), 0o644)
	cfg, _ = Load(dir)
	if got := strings.Join(cfg.Check(), "\n"); !strings.Contains(got, "bucket arti-output is dev.yaml's output bucket and obt.yaml's models bucket") {
		t.Errorf("an output bucket used as another's models bucket: problems %q", got)
	}
}

func TestSetValueKeepsLayout(t *testing.T) {
	dir := copyExample(t)
	for _, c := range []struct {
		file, from, to string
		keys           []string
	}{
		{"operator.yaml", "latest: v0.1.160 ", "latest: v9.8.7 ", []string{"docker", "latest"}},
		{"customers/dev.yaml", "image: v0.1.160 ", "image: v9.8.7 ", []string{"image"}},
	} {
		path := filepath.Join(dir, c.file)
		before, _ := os.ReadFile(path)
		if err := SetValue(path, "v9.8.7", c.keys...); err != nil {
			t.Fatal(err)
		}
		after, _ := os.ReadFile(path)
		if want := strings.Replace(string(before), c.from, c.to, 1); string(after) != want {
			t.Errorf("SetValue changed more than the tag in %s:\n%s", c.file, after)
		}
	}
	cfg, err := Load(dir)
	if err != nil || cfg.Operator.Docker.Latest != "v9.8.7" || cfg.Customers[0].Image != "v9.8.7" {
		t.Errorf("latest = %q, image = %q, err %v", cfg.Operator.Docker.Latest, cfg.Customers[0].Image, err)
	}
	if err := SetValue(filepath.Join(dir, "operator.yaml"), "x", "docker"); err == nil {
		t.Error("SetValue on a mapping gave no error")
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

func TestRecords(t *testing.T) {
	cfg, err := Load(exampleDir)
	if err != nil {
		t.Fatal(err)
	}
	records, err := cfg.Records("abc1234")
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{
		"host:view.arti2.workers.dev": "dev",
		"host:run.arti2.workers.dev":  "dev",
	} {
		if records[key] != want {
			t.Errorf("%s = %q, want %q", key, records[key], want)
		}
	}
	for _, want := range []string{`"input":"arti-input"`, `"endpoint":"gb0sb7j7fauouy"`, `"image":"garyngriswold/arti2:v0.1.160"`} {
		if !strings.Contains(records["customer:dev"], want) {
			t.Errorf("customer:dev = %s, lacks %s", records["customer:dev"], want)
		}
	}
	if !strings.Contains(records["operator"], `"config_commit":"abc1234"`) || strings.Contains(records["operator"], "docker") {
		t.Errorf("operator = %s", records["operator"])
	}
	if got := cfg.WorkerHostnames("view"); len(got) != 1 || got[0] != "view.arti2.workers.dev" {
		t.Errorf("view hostnames = %v", got)
	}
}

func TestHostnameChecks(t *testing.T) {
	dir := copyExample(t)
	edit(t, filepath.Join(dir, "customers/dev.yaml"), "run.arti2.workers.dev", "www.arti2.workers.dev")
	edit(t, filepath.Join(dir, "customers/dev.yaml"), "view.arti2.workers.dev", "view.workers.dev")
	cfg, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(cfg.Check(), "\n")
	for _, want := range []string{"www.arti2.workers.dev must start with run. or view.", "view.workers.dev must be <worker>.<subdomain>.workers.dev"} {
		if !strings.Contains(got, want) {
			t.Errorf("problems lack %q; got:\n%s", want, got)
		}
	}
}

func TestGet(t *testing.T) {
	cfg, err := Load(exampleDir)
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		"customer.dev.runpod.endpoint": "gb0sb7j7fauouy",
		"operator.docker.repository":   "garyngriswold/arti2",
		"operator.job.timeout_minutes": "1000",
	} {
		if got, err := cfg.Get(path); err != nil || got != want {
			t.Errorf("Get(%s) = %q, %v; want %q", path, got, err, want)
		}
	}
	for _, path := range []string{"customer.nobody.buckets", "operator.docker.nope", "secrets.x"} {
		if _, err := cfg.Get(path); err == nil {
			t.Errorf("Get(%s) gave no error", path)
		}
	}
}
