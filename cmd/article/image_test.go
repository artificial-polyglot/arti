package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/artificial-polyglot/arti/cmd/article/config"
)

func TestContainerEnv(t *testing.T) {
	cfg := &config.Config{}
	cfg.Operator.Storage = config.Storage{Endpoint: "https://r2.example", Region: "auto"}
	c := config.Customer{Customer: "acme",
		Hostnames: []string{"run.x.workers.dev", "view.x.workers.dev", "run.acme.example", "view.acme.example"}}
	shared := map[string]string{}
	for _, n := range sharedSecrets {
		shared[n] = "value-of-" + n
	}
	refs := containerEnv(cfg, c, shared, "dbp", true)
	if refs["FCBH_DBP_KEY"] != "{{ RUNPOD_SECRET_acme_FCBH_DBP_KEY }}" || refs["S3_ACCESS_KEY_ID"] != "{{ RUNPOD_SECRET_S3_ACCESS_KEY_ID }}" ||
		refs["S3_ENDPOINT_URL"] != "https://r2.example" || refs["S3_REGION"] != "auto" || refs["ARTI_VIEW_URL"] != "https://view.acme.example" || len(refs) != 12 {
		t.Errorf("references: %v", refs)
	}
	for k, v := range refs {
		if strings.HasPrefix(v, "value-of-") || v == "dbp" {
			t.Errorf("a secret value reached the endpoint's environment: %s", k)
		}
	}
	vals := containerEnv(cfg, c, shared, "dbp", false)
	if vals["FCBH_DBP_KEY"] != "dbp" || vals["SMTP_PASSWORD"] != "value-of-SMTP_PASSWORD" || len(vals) != 12 {
		t.Errorf("values: %v", vals)
	}
}

func TestSubmitURL(t *testing.T) {
	out := "✓ Created web function submit => https://gary-griswold--arti-submit.us-east.modal.run\n"
	if got := submitURL(out); got != "https://gary-griswold--arti-submit.us-east.modal.run" {
		t.Errorf("got %q", got)
	}
}

// fakeRunPod serves the secrets list and an endpoint's health and settings.
type fakeRunPod struct {
	mu       sync.Mutex
	workers  int // reported by health until max is 0
	inJob    bool
	limits   map[string]any
	patches  []string
	secretOp []string
}

func (f *fakeRunPod) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case strings.HasSuffix(r.URL.Path, "/health"):
		h := endpointHealth{Jobs: map[string]int{}, Workers: map[string]int{"idle": f.workers}}
		if f.inJob {
			h.Jobs["inProgress"] = 1
		}
		json.NewEncoder(w).Encode(h)
	case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/account/secrets"):
		w.Write([]byte(`{"secrets":[{"id":"s1","name":"OLD"}]}`))
	case strings.Contains(r.URL.Path, "/account/secrets"):
		var body map[string]string
		json.NewDecoder(r.Body).Decode(&body)
		f.secretOp = append(f.secretOp, r.Method+" "+r.URL.Path+" "+body["name"])
	case r.Method == http.MethodGet:
		data, _ := json.Marshal(f.limits)
		json.NewEncoder(w).Encode(endpointInfo{Workers: data})
	case r.Method == http.MethodPatch:
		var body struct {
			Workers map[string]any `json:"workers"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		data, _ := json.Marshal(body.Workers)
		f.patches = append(f.patches, string(data))
		if body.Workers["max"] == float64(0) {
			f.workers = 0
		}
	}
}

func TestRestartWorkers(t *testing.T) {
	workerPoll = 10 * time.Millisecond
	f := &fakeRunPod{workers: 1, limits: map[string]any{"max": 1, "min": 0, "idleTimeout": 12}}
	srv := httptest.NewServer(f)
	defer srv.Close()
	r := runpodClient{http: srv.Client()}
	old := runpodJobAPIForTest(srv.URL)
	defer old()
	note, err := r.restartWorkers("ep", srv.URL+"/serverless/ep", "img")
	if err != nil || note != "" {
		t.Fatalf("note %q, err %v", note, err)
	}
	if len(f.patches) != 2 || !strings.Contains(f.patches[0], `"max":0`) || !strings.Contains(f.patches[1], `"max":1`) || !strings.Contains(f.patches[1], `"idleTimeout":12`) {
		t.Errorf("patches %v", f.patches)
	}

	f.inJob, f.workers, f.patches = true, 1, nil
	note, err = r.restartWorkers("ep", srv.URL+"/serverless/ep", "img")
	if err != nil || !strings.Contains(note, "a job is running") || len(f.patches) != 0 {
		t.Errorf("busy: note %q, err %v, patches %v", note, err, f.patches)
	}
}

func TestPutSecrets(t *testing.T) {
	f := &fakeRunPod{}
	srv := httptest.NewServer(f)
	defer srv.Close()
	defer runpodAPIForTest(srv.URL)()
	r := runpodClient{http: srv.Client()}
	if err := r.putSecrets(map[string]string{"OLD": "x", "NEW": "y"}); err != nil {
		t.Fatal(err)
	}
	want := []string{"POST /account/secrets NEW", "PATCH /account/secrets/s1 "}
	if strings.Join(f.secretOp, "|") != strings.Join(want, "|") {
		t.Errorf("got %v, want %v", f.secretOp, want)
	}
}

func runpodJobAPIForTest(url string) func() {
	old := runpodJobAPI
	runpodJobAPI = url
	return func() { runpodJobAPI = old }
}

func runpodAPIForTest(url string) func() {
	old := runpodAPI
	runpodAPI = url
	return func() { runpodAPI = old }
}

// fakeEndpoint is one serverless endpoint whose PATCHes change it, for runpodInstall.
type fakeEndpoint struct {
	mu    sync.Mutex
	state map[string]any
}

func (f *fakeEndpoint) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case strings.HasSuffix(r.URL.Path, "/health"):
		json.NewEncoder(w).Encode(endpointHealth{Jobs: map[string]int{}, Workers: map[string]int{}})
	case strings.HasSuffix(r.URL.Path, "/account/secrets") && r.Method == http.MethodGet:
		w.Write([]byte(`{"secrets":[]}`))
	case strings.Contains(r.URL.Path, "/account/secrets"):
	case r.Method == http.MethodGet:
		json.NewEncoder(w).Encode(f.state)
	case r.Method == http.MethodPatch:
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		for k, v := range body {
			f.state[k] = v
		}
	}
}

func TestRunpodInstallRegistryAndDisk(t *testing.T) {
	t.Setenv("RUNPOD_API_KEY", "test")
	workerPoll = 10 * time.Millisecond
	f := &fakeEndpoint{state: map[string]any{"image": "old", "disk": 5, "workers": map[string]any{"max": 1, "min": 0}}}
	srv := httptest.NewServer(f)
	defer srv.Close()
	defer runpodAPIForTest(srv.URL)()
	defer runpodJobAPIForTest(srv.URL)()
	cfg := &config.Config{}
	cfg.Operator.RunPod.Registry = "reg123"
	c := config.Customer{Customer: "qa", RunPod: config.CustomerRunPod{Endpoint: "ep"}}
	shared := map[string]string{}
	for _, n := range sharedSecrets {
		shared[n] = "v"
	}
	if _, err := runpodInstall(cfg, c, "repo:v1", shared, "dbp"); err != nil {
		t.Fatal(err)
	}
	if f.state["registry"] != "reg123" || f.state["image"] != "repo:v1" || f.state["disk"] != float64(100) {
		t.Errorf("endpoint after image set: %v", f.state)
	}
}
