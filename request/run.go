package request

import (
	"fmt"
	"os"
	"strings"
)

// Run records where and how a request was run.  A template gives only Platform, which says where
// the run page submits the request.  The run Worker then writes the section again when it submits,
// keeping that platform and filling in only the fields that apply to it (cmd/article/SPEC.md
// 3.13).  arti reads it as information only: nothing in it changes what the run does.
type Run struct {
	Platform       string `yaml:"platform,omitempty" json:"platform,omitempty"`               // runpod, runpod_pod or modal
	Customer       string `yaml:"customer,omitempty" json:"customer,omitempty"`               // the customer whose run page submitted it
	SubmittedBy    string `yaml:"submitted_by,omitempty" json:"submitted_by,omitempty"`       // the sign-in email
	SubmittedAt    string `yaml:"submitted_at,omitempty" json:"submitted_at,omitempty"`       // UTC, RFC 3339
	Image          string `yaml:"image,omitempty" json:"image,omitempty"`                     // the image asked for, repository:tag
	ConfigCommit   string `yaml:"config_commit,omitempty" json:"config_commit,omitempty"`     // the arti_config commit in Workers KV
	TimeoutMinutes int    `yaml:"timeout_minutes,omitempty" json:"timeout_minutes,omitempty"` // the run's time limit
	Endpoint       string `yaml:"endpoint,omitempty" json:"endpoint,omitempty"`               // runpod, runpod_pod: the serverless endpoint
	Environment    string `yaml:"environment,omitempty" json:"environment,omitempty"`         // modal: the Modal environment
	GPU            string `yaml:"gpu,omitempty" json:"gpu,omitempty"`                         // the GPU asked for (serverless: the endpoint's GPU pool)
}

// RunPlatforms are the values of run.platform.  The run page's runner_client.js has the same list.
var RunPlatforms = []string{"runpod", "runpod_pod", "modal"}

// runDescription is one log line about this run: the run section, the build that is running
// (ARTI_VERSION, which build sets in the image) and the platform's id for the job, which is known
// only once it runs.
func runDescription(run Run, getenv func(string) string) string {
	var parts []string
	add := func(name, value string) {
		if value != "" {
			parts = append(parts, name+"="+value)
		}
	}
	version := getenv("ARTI_VERSION")
	if version == "" {
		version = "unknown (not a built image)"
	}
	add("arti", version)
	add("platform", run.Platform)
	add("customer", run.Customer)
	add("submitted_by", run.SubmittedBy)
	add("submitted_at", run.SubmittedAt)
	add("image", run.Image)
	add("config_commit", run.ConfigCommit)
	add("endpoint", run.Endpoint)
	add("environment", run.Environment)
	add("gpu", run.GPU)
	if run.TimeoutMinutes > 0 {
		add("timeout_minutes", fmt.Sprint(run.TimeoutMinutes))
	}
	add("job", getenv("ARTI_JOB_ID"))
	add("pod", getenv("RUNPOD_POD_ID"))
	return "Run: " + strings.Join(parts, " ")
}

// DescribeRun is runDescription with the process's environment.
func DescribeRun(run Run) string { return runDescription(run, os.Getenv) }
