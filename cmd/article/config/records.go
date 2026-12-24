package config

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// workers are the Cloudflare workers article deploys.  A hostname's first label names its Worker
// (SPEC.md 3.4).
var workers = []string{"run", "view"}

// Records are the Workers KV keys and JSON values config push writes (SPEC.md O1).  commit is
// the arti_config commit being pushed.
func (c *Config) Records(commit string) (map[string]string, error) {
	op := c.Operator
	records := map[string]any{
		"operator": map[string]any{
			"storage":       map[string]any{"endpoint": op.Storage.Endpoint, "region": op.Storage.Region},
			"job":           map[string]any{"app_name": op.Job.AppName, "timeout_minutes": op.Job.TimeoutMinutes},
			"pod":           map[string]any{"gpu": op.Pod.GPU, "min_cuda": op.Pod.MinCUDA, "disk_gb": op.Pod.DiskGB},
			"modal":         map[string]any{"workspace": op.Modal.Workspace, "gpu": op.Modal.GPU},
			"config_commit": commit,
		},
	}
	for _, cust := range c.Customers {
		records["customer:"+cust.Customer] = map[string]any{
			"customer":  cust.Customer,
			"image":     op.Docker.Repository + ":" + cust.Image, // what image set installs
			"buckets":   map[string]any{"input": cust.Buckets.Input, "output": cust.Buckets.Output, "models": cust.Buckets.Models},
			"platforms": cust.Platforms,
			"runpod":    map[string]any{"endpoint": cust.RunPod.Endpoint},
			"modal":     map[string]any{"environment": cust.Modal.Environment, "submit_url": cust.Modal.SubmitURL},
		}
		for _, h := range cust.Hostnames {
			records["host:"+h] = cust.Customer
		}
	}
	out := map[string]string{}
	for key, value := range records {
		if s, ok := value.(string); ok {
			out[key] = s
			continue
		}
		data, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		out[key] = string(data)
	}
	return out, nil
}

// IsManagedKey says whether config push owns key, so it may delete it when no file produces it.
func IsManagedKey(key string) bool {
	return key == "operator" || strings.HasPrefix(key, "customer:") || strings.HasPrefix(key, "host:")
}

// WorkerHostnames lists every customer's hostnames served by worker, sorted.
func (c *Config) WorkerHostnames(worker string) []string {
	var hosts []string
	for _, cust := range c.Customers {
		for _, h := range cust.Hostnames {
			if HostWorker(h) == worker {
				hosts = append(hosts, h)
			}
		}
	}
	slices.Sort(hosts)
	return hosts
}

// ViewURL is the address of the customer's view Worker, or "" if it has none.  The customer's own
// hostname is chosen before a workers.dev one.
func (c Customer) ViewURL() string {
	var url string
	for _, h := range c.Hostnames {
		if HostWorker(h) == "view" && (url == "" || !IsWorkersDev(h)) {
			url = "https://" + h
			if !IsWorkersDev(h) {
				break
			}
		}
	}
	return url
}

// HostWorker is the Worker a hostname belongs to: its first label, if that is a Worker's name.
func HostWorker(host string) string {
	first, _, _ := strings.Cut(host, ".")
	if slices.Contains(workers, first) {
		return first
	}
	return ""
}

// IsWorkersDev says whether host is a workers.dev address, served by turning on workers_dev
// rather than by a route.
func IsWorkersDev(host string) bool {
	return strings.HasSuffix(host, ".workers.dev")
}

// checkHostname returns a problem with host, or "".
func checkHostname(file, host string) string {
	switch {
	case HostWorker(host) == "":
		return fmt.Sprintf("%s: hostname %s must start with run. or view., naming its Worker", file, host)
	case IsWorkersDev(host) && strings.Count(host, ".") != 3:
		return fmt.Sprintf("%s: hostname %s must be <worker>.<subdomain>.workers.dev", file, host)
	}
	return ""
}

// Get returns the non-secret value at a dotted path, such as operator.docker.latest or
// customer.dev.runpod.endpoint, formatted as YAML (a scalar prints bare).
func (c *Config) Get(path string) (string, error) {
	parts := strings.Split(path, ".")
	var root any
	switch {
	case parts[0] == "operator":
		root, parts = c.Operator, parts[1:]
	case parts[0] == "customer" && len(parts) >= 2:
		i := slices.IndexFunc(c.Customers, func(cust Customer) bool { return cust.Customer == parts[1] })
		if i < 0 {
			return "", fmt.Errorf("no customer %s", parts[1])
		}
		root, parts = c.Customers[i], parts[2:]
	default:
		return "", fmt.Errorf("%s: a path starts with operator. or customer.NAME.", path)
	}
	data, err := yaml.Marshal(root)
	if err != nil {
		return "", err
	}
	var node any
	if err := yaml.Unmarshal(data, &node); err != nil {
		return "", err
	}
	for _, part := range parts {
		m, ok := node.(map[string]any)
		if !ok {
			return "", fmt.Errorf("%s: %s is not a section", path, part)
		}
		if node, ok = m[part]; !ok {
			return "", fmt.Errorf("%s: no field %s", path, part)
		}
	}
	if _, isMap := node.(map[string]any); !isMap {
		if _, isList := node.([]any); !isList {
			return fmt.Sprint(node), nil
		}
	}
	out, err := yaml.Marshal(node)
	return strings.TrimRight(string(out), "\n"), err
}
