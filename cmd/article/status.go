package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"slices"

	"github.com/artificial-polyglot/arti/utility/secret"
)

// status shows, for each customer, the page URLs, the RunPod endpoint's image with its jobs and
// workers, and the Modal app's state and running containers.  It changes nothing.
func status(opt options) error {
	cfg, err := loadConfig(opt)
	if err != nil {
		return err
	}
	fmt.Printf("last build: %s:%s\n", cfg.Operator.Docker.Repository, cfg.Operator.Docker.Latest)
	rp := runpodClient{key: secret.Get("RUNPOD_API_KEY"), http: httpClient}
	for _, c := range cfg.Customers {
		if opt.customer != "" && c.Customer != opt.customer {
			continue
		}
		fmt.Printf("\ncustomer %s, image %s\n", c.Customer, c.Image)
		for _, h := range c.Hostnames {
			fmt.Printf("  page      https://%s/\n", h)
		}
		if slices.Contains(c.Platforms, "runpod") || slices.Contains(c.Platforms, "pod") {
			fmt.Printf("  runpod    %s\n", runpodStatus(rp, c.RunPod.Endpoint, cfg.Operator.Docker.Repository+":"+c.Image))
		}
		if slices.Contains(c.Platforms, "modal") {
			fmt.Printf("  modal     %s\n", modalStatus(c.Modal.Environment))
		}
	}
	return nil
}

// runpodStatus describes the endpoint, and says so when its image is not the customer's (want).
func runpodStatus(rp runpodClient, endpoint, want string) string {
	if rp.key == "" {
		return "RUNPOD_API_KEY is not in the credential store"
	}
	var info endpointInfo
	if err := rp.call(http.MethodGet, runpodAPI+"/serverless/"+endpoint, nil, &info); err != nil {
		return "endpoint " + endpoint + ": " + err.Error()
	}
	if info.Image != want {
		info.Image += " (NOT the customer's " + want + "; run article image set --customer NAME)"
	}
	h, err := rp.health(endpoint)
	if err != nil {
		return fmt.Sprintf("endpoint %s, image %s; health: %v", endpoint, info.Image, err)
	}
	return fmt.Sprintf("endpoint %s, image %s; jobs running %d, queued %d; workers %d (running %d)",
		endpoint, info.Image, h.Jobs["inProgress"], h.Jobs["inQueue"], total(h.Workers), h.Workers["running"])
}

func modalStatus(envName string) string {
	tokenID, tokenSecret := secret.Get("MODAL_TOKEN_ID"), secret.Get("MODAL_TOKEN_SECRET")
	if tokenID == "" || tokenSecret == "" {
		return "MODAL_TOKEN_ID and MODAL_TOKEN_SECRET are not in the credential store"
	}
	cmd := exec.Command("modal", "app", "list", "--env", envName, "--json")
	cmd.Env = append(os.Environ(), "MODAL_TOKEN_ID="+tokenID, "MODAL_TOKEN_SECRET="+tokenSecret)
	out, err := cmd.Output()
	if err != nil {
		return "environment " + envName + ": modal app list: " + err.Error()
	}
	var apps []struct {
		Description string `json:"description"`
		State       string `json:"state"`
		Tasks       string `json:"tasks"`
		CreatedAt   string `json:"created_at"`
	}
	if err := json.Unmarshal(out, &apps); err != nil {
		return "environment " + envName + ": " + err.Error()
	}
	for _, a := range apps {
		if a.Description == "arti" && a.State == "deployed" {
			return fmt.Sprintf("environment %s, app arti deployed (created %s); containers running %s", envName, a.CreatedAt, a.Tasks)
		}
	}
	return "environment " + envName + ": the arti app is not deployed; run article image set"
}
