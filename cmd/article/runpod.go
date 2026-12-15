package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"time"

	"github.com/artificial-polyglot/arti/cmd/article/config"
	"github.com/artificial-polyglot/arti/utility/secret"
)

// RunPod's management API (secrets, endpoints) and its job API (an endpoint's health).  Variables
// so the tests can point them at a fake.
var (
	runpodAPI    = "https://api.runpod.io/v2"
	runpodJobAPI = "https://api.runpod.ai/v2"
)

// How long image set waits for an endpoint's workers to stop.
var (
	workerStopWait = 3 * time.Minute
	workerPoll     = 5 * time.Second
)

func runpodSecretRef(name string) string { return "{{ RUNPOD_SECRET_" + name + " }}" }

// runpodCustomerSecret is the RunPod secret holding a customer's FCBH DBP key (SPEC.md O4).
func runpodCustomerSecret(customer string) string { return customer + "_FCBH_DBP_KEY" }

type runpodClient struct {
	key  string
	http *http.Client
}

// call sends a request to RunPod and decodes the reply into out.  Request bodies may hold secret
// values, so an error quotes only RunPod's reply, never what was sent.
func (r runpodClient) call(method, url string, body, out any) error {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+r.key)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := r.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	reply, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("%s %s: %s: %s", method, url, resp.Status, runpodReason(reply))
	}
	if out != nil && len(reply) > 0 {
		return json.Unmarshal(reply, out)
	}
	return nil
}

// runpodReason picks RunPod's explanation out of an error reply.
func runpodReason(reply []byte) string {
	var e struct {
		Detail  any    `json:"detail"`
		Error   any    `json:"error"`
		Message string `json:"message"`
	}
	if json.Unmarshal(reply, &e) == nil {
		for _, v := range []any{e.Detail, e.Error, e.Message} {
			if s := fmt.Sprint(v); v != nil && s != "" && s != "<nil>" {
				return s
			}
		}
	}
	if len(reply) > 300 {
		reply = reply[:300]
	}
	return string(reply)
}

// runpodInstall writes the RunPod secrets, sets the customer's endpoint's image and environment,
// and restarts its workers.  It returns a note when a running job kept the workers from restarting.
func runpodInstall(cfg *config.Config, c config.Customer, image string, shared map[string]string, dbpKey string) (string, error) {
	key := secret.Get("RUNPOD_API_KEY")
	if key == "" {
		return "", errors.New("RUNPOD_API_KEY is not in the credential store")
	}
	rp := runpodClient{key: key, http: httpClient}

	values := maps.Clone(shared)
	values[runpodCustomerSecret(c.Customer)] = dbpKey
	if err := rp.putSecrets(values); err != nil {
		return "", err
	}

	endpoint := c.RunPod.Endpoint
	url := runpodAPI + "/serverless/" + endpoint
	var before endpointInfo
	if err := rp.call(http.MethodGet, url, nil, &before); err != nil {
		return "", err
	}
	env := containerEnv(cfg, c, shared, dbpKey, true)
	for _, name := range slices.Sorted(maps.Keys(before.Env)) {
		if _, kept := env[name]; !kept {
			fmt.Printf("  endpoint %s: removing %s from its environment\n", endpoint, name)
		}
	}
	patch := map[string]any{"image": image, "env": env}
	if before.Disk < endpointDiskGB {
		patch["disk"] = endpointDiskGB
		fmt.Printf("  endpoint %s: raising its container disk from %d GB to %d GB\n", endpoint, before.Disk, endpointDiskGB)
	}
	if registry := cfg.Operator.RunPod.Registry; registry != "" {
		patch["registry"] = registry
		if before.Registry != registry {
			fmt.Printf("  endpoint %s: setting its registry credential to %s (operator.yaml runpod.registry)\n", endpoint, registry)
		}
	} else if before.Registry == "" {
		fmt.Printf("  endpoint %s has no registry credential; if the repository is private, set runpod.registry in operator.yaml\n", endpoint)
	}
	if err := rp.call(http.MethodPatch, url, patch, nil); err != nil {
		return "", err
	}
	var after endpointInfo
	if err := rp.call(http.MethodGet, url, nil, &after); err != nil {
		return "", err
	}
	if after.Image != image {
		return "", fmt.Errorf("endpoint %s reports image %s, not %s", endpoint, after.Image, image)
	}
	if after.Disk < endpointDiskGB {
		return "", fmt.Errorf("endpoint %s reports a %d GB container disk, not %d GB; RunPod did not take the change", endpoint, after.Disk, endpointDiskGB)
	}
	if registry := cfg.Operator.RunPod.Registry; registry != "" && after.Registry != registry {
		return "", fmt.Errorf("endpoint %s reports registry credential %q, not %s; set it in the RunPod console", endpoint, after.Registry, registry)
	}
	if !maps.Equal(after.Env, env) {
		return "", fmt.Errorf("endpoint %s's environment is not what was set; check it in the RunPod console", endpoint)
	}
	fmt.Printf("  endpoint %s now uses %s, with %d environment variables\n", endpoint, image, len(env))
	return rp.restartWorkers(endpoint, url, image)
}

// endpointDiskGB is the container disk every endpoint gets at least: the image (conda, torch and
// the baked-in base models) and a run's data.  dev's endpoint has had 100 GB from the start;
// RunPod's console gives a new endpoint less and has no field to change it.
const endpointDiskGB = 100

type endpointInfo struct {
	Image    string            `json:"image"`
	Registry string            `json:"registry"`
	Disk     int               `json:"disk"`
	Env      map[string]string `json:"env"`
	Workers  json.RawMessage   `json:"workers"`
}

// putSecrets creates each RunPod secret, or replaces the value of one that exists.  RunPod never
// returns a secret's value, so every value is written each time.
func (r runpodClient) putSecrets(values map[string]string) error {
	var list struct {
		Secrets []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"secrets"`
	}
	if err := r.call(http.MethodGet, runpodAPI+"/account/secrets", nil, &list); err != nil {
		return err
	}
	ids := map[string]string{}
	for _, s := range list.Secrets {
		ids[s.Name] = s.ID
	}
	var created, updated []string
	for _, name := range slices.Sorted(maps.Keys(values)) {
		var err error
		if id, ok := ids[name]; ok {
			err = r.call(http.MethodPatch, runpodAPI+"/account/secrets/"+id, map[string]string{"value": values[name]}, nil)
			updated = append(updated, name)
		} else {
			err = r.call(http.MethodPost, runpodAPI+"/account/secrets", map[string]string{"name": name, "value": values[name]}, nil)
			created = append(created, name)
		}
		if err != nil {
			return fmt.Errorf("RunPod secret %s: %w (the key needs secrets read/write)", name, err)
		}
	}
	if len(created) > 0 {
		fmt.Printf("  RunPod secrets created: %v\n", created)
	}
	fmt.Printf("  RunPod secrets updated: %v\n", updated)
	return nil
}

type endpointHealth struct {
	Jobs    map[string]int `json:"jobs"`
	Workers map[string]int `json:"workers"`
}

func (r runpodClient) health(endpoint string) (endpointHealth, error) {
	var h endpointHealth
	err := r.call(http.MethodGet, runpodJobAPI+"/"+endpoint+"/health", nil, &h)
	return h, err
}

func total(counts map[string]int) int {
	n := 0
	for _, v := range counts {
		n += v
	}
	return n
}

// restartWorkers makes the endpoint drop workers started with the old image: it allows none,
// waits until RunPod reports none, and puts the old limits back.  If a job is running it leaves the
// workers alone, because stopping them would stop the job.
func (r runpodClient) restartWorkers(endpoint, url, image string) (string, error) {
	h, err := r.health(endpoint)
	if err != nil {
		return "", err
	}
	if h.Jobs["inProgress"]+h.Workers["running"] > 0 {
		return "a job is running on endpoint " + endpoint + ", so its workers were not restarted; " +
			"idle workers may still have the old image: run image set again when the job is done", nil
	}
	if total(h.Workers) == 0 {
		fmt.Printf("  no workers were started; the next job starts one with %s\n", image)
		return "", nil
	}
	var info endpointInfo
	if err := r.call(http.MethodGet, url, nil, &info); err != nil {
		return "", err
	}
	var limits map[string]any
	if err := json.Unmarshal(info.Workers, &limits); err != nil || limits == nil {
		return "", fmt.Errorf("endpoint %s gave no workers settings", endpoint)
	}
	stopped := maps.Clone(limits)
	stopped["max"], stopped["min"] = 0, 0
	if err := r.call(http.MethodPatch, url, map[string]any{"workers": stopped}, nil); err != nil {
		return "", err
	}
	// The old limits go back whatever happens while waiting.
	defer func() {
		if err := r.call(http.MethodPatch, url, map[string]any{"workers": limits}, nil); err != nil {
			fmt.Printf("  could not restore the workers; set them in the RunPod console to %s: %v\n", info.Workers, err)
		} else {
			fmt.Printf("  workers restored to %s\n", info.Workers)
		}
	}()
	fmt.Println("  stopping the endpoint's workers...")
	for deadline := time.Now().Add(workerStopWait); time.Now().Before(deadline); time.Sleep(workerPoll) {
		h, err := r.health(endpoint)
		if err != nil {
			return "", err
		}
		if total(h.Workers) == 0 {
			fmt.Printf("  the old workers are gone; the next job starts a new worker with %s\n", image)
			return "", nil
		}
	}
	return "", fmt.Errorf("the workers of endpoint %s had not stopped after %v; check its Workers tab", endpoint, workerStopWait)
}
