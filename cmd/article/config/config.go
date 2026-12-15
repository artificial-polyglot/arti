// Package config reads and checks article's configuration files: operator.yaml and
// customers/<customer>.yaml in the arti_config folder (cmd/article/SPEC.md, sections 2.1 to 2.3
// and 3.1).
package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// EnvConfigDir names the configuration folder when --config-dir is not given.
const EnvConfigDir = "ARTI_CONFIG_DIR"

// SiblingDir is the configuration folder's name beside the arti checkout.
const SiblingDir = "arti_config"

type Operator struct {
	Docker     Docker         `yaml:"docker"`
	Cloudflare Cloudflare     `yaml:"cloudflare"`
	Storage    Storage        `yaml:"storage"`
	Job        Job            `yaml:"job"`
	Pod        Pod            `yaml:"pod"`
	RunPod     OperatorRunPod `yaml:"runpod"`
	Modal      Modal          `yaml:"modal"`
	Ntfy       Ntfy           `yaml:"ntfy"`
	Access     OperatorAccess `yaml:"access"`
}

// OperatorRunPod holds the operator's RunPod settings that every customer's endpoint shares.
type OperatorRunPod struct {
	// Registry is the id of the RunPod container registry credential (Docker Hub login) that
	// image set puts on every endpoint; empty while the repository is public.
	Registry string `yaml:"registry"`
}

// OperatorAccess lists the operator's sign-in addresses, which access push adds to every
// customer's Access policy.
type OperatorAccess struct {
	Emails []string `yaml:"emails"`
}

type Docker struct {
	Repository string `yaml:"repository"` // namespace/name on Docker Hub
	Latest     string `yaml:"latest"`     // the tag build last pushed; build writes it
}

type Cloudflare struct {
	AccountID     string `yaml:"account_id"`
	KVNamespaceID string `yaml:"kv_namespace_id"`
}

type Storage struct {
	Endpoint string `yaml:"endpoint"`
	Region   string `yaml:"region"`
}

type Job struct {
	AppName        string `yaml:"app_name"`
	TimeoutMinutes int    `yaml:"timeout_minutes"`
}

type Pod struct {
	GPU     string `yaml:"gpu"`
	MinCUDA string `yaml:"min_cuda"`
	DiskGB  int    `yaml:"disk_gb"`
}

type Modal struct {
	Workspace      string `yaml:"workspace"`
	GPU            string `yaml:"gpu"`
	RegistrySecret string `yaml:"registry_secret"`
}

type Ntfy struct {
	BuildTopic string `yaml:"build_topic"`
}

type Customer struct {
	File      string         `yaml:"-"` // the file's base name, such as dev.yaml
	Customer  string         `yaml:"customer"`
	Image     string         `yaml:"image"` // the tag image set installs for this customer
	Hostnames []string       `yaml:"hostnames"`
	Access    Access         `yaml:"access"`
	Buckets   Buckets        `yaml:"buckets"`
	Platforms []string       `yaml:"platforms"`
	RunPod    CustomerRunPod `yaml:"runpod"`
	Modal     CustomerModal  `yaml:"modal"`
}

type Access struct {
	Emails       []string `yaml:"emails"`
	EmailDomains []string `yaml:"email_domains"`
	IdPGroups    []string `yaml:"idp_groups"`
}

type Buckets struct {
	Input  string `yaml:"input"`
	Output string `yaml:"output"`
	Models string `yaml:"models"`
}

type CustomerRunPod struct {
	Endpoint string `yaml:"endpoint"`
}

type CustomerModal struct {
	Environment string `yaml:"environment"`
	SubmitURL   string `yaml:"submit_url"`
}

// Config is one configuration folder, read and decoded.
type Config struct {
	Dir       string
	Operator  Operator
	Customers []Customer // sorted by name
}

// CustomerPath is a customer file's path relative to the folder, as git and Commit take it.
func CustomerPath(name string) string { return filepath.Join("customers", name+".yaml") }

// OperatorFile is the path of operator.yaml in the folder.
func (c *Config) OperatorFile() string { return filepath.Join(c.Dir, "operator.yaml") }

// FindDir returns the configuration folder: flagDir if given, else $ARTI_CONFIG_DIR, else
// arti_config beside the git checkout that holds the current directory.
func FindDir(flagDir string) (string, error) {
	dir, from := flagDir, "--config-dir"
	if dir == "" {
		dir, from = os.Getenv(EnvConfigDir), EnvConfigDir
	}
	if dir == "" {
		out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
		if err != nil {
			return "", errors.New("no configuration folder: give --config-dir or set " + EnvConfigDir +
				", or run article inside the arti checkout, with " + SiblingDir + " beside it")
		}
		dir = filepath.Join(filepath.Dir(strings.TrimSpace(string(out))), SiblingDir)
		from = "beside the arti checkout"
	}
	info, err := os.Stat(filepath.Join(dir, "operator.yaml"))
	if err != nil || info.IsDir() {
		return "", fmt.Errorf("%s (%s) has no operator.yaml; create the folder by copying arti's config.example/", dir, from)
	}
	return filepath.Abs(dir)
}

// Load reads operator.yaml and every customers/*.yaml in dir, with strict decoding, so a
// misspelt field is an error.  It does not validate the values; see Check.
func Load(dir string) (*Config, error) {
	cfg := &Config{Dir: dir}
	if err := decodeFile(cfg.OperatorFile(), &cfg.Operator); err != nil {
		return nil, err
	}
	files, err := filepath.Glob(filepath.Join(dir, "customers", "*.yaml"))
	if err != nil {
		return nil, err
	}
	slices.Sort(files)
	for _, file := range files {
		cust := Customer{File: filepath.Base(file)}
		if err := decodeFile(file, &cust); err != nil {
			return nil, err
		}
		cfg.Customers = append(cfg.Customers, cust)
	}
	return cfg, nil
}

func decodeFile(path string, into any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(into); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

var (
	repositoryPattern = regexp.MustCompile(`^[a-z0-9]+(?:[._-][a-z0-9]+)*/[a-z0-9]+(?:[._-][a-z0-9]+)*$`)
	tagPattern        = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$`)
	// VersionPattern is the form build accepts for a new tag.
	VersionPattern = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)
	namePattern    = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	emailPattern   = regexp.MustCompile(`^[^@\s]+@[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)+$`)
	domainPattern  = regexp.MustCompile(`^[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)+$`)
	knownPlatforms = []string{"runpod", "pod", "modal"}
)

// Check validates the files' values (section 3.1, the checks that need no network or secrets),
// and returns every problem found.
func (c *Config) Check() []string {
	var problems []string
	add := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }
	op := c.Operator
	need := func(field, value string) {
		if strings.TrimSpace(value) == "" {
			add("operator.yaml: %s is missing", field)
		}
	}
	need("docker.repository", op.Docker.Repository)
	if op.Docker.Repository != "" && !repositoryPattern.MatchString(op.Docker.Repository) {
		add("operator.yaml: docker.repository %q is not namespace/name", op.Docker.Repository)
	}
	if op.Docker.Latest != "" && !tagPattern.MatchString(op.Docker.Latest) {
		add("operator.yaml: docker.latest %q is not a Docker tag", op.Docker.Latest)
	}
	need("cloudflare.account_id", op.Cloudflare.AccountID)
	need("cloudflare.kv_namespace_id", op.Cloudflare.KVNamespaceID)
	need("storage.region", op.Storage.Region)
	need("job.app_name", op.Job.AppName)
	if op.Job.TimeoutMinutes <= 0 {
		add("operator.yaml: job.timeout_minutes must be more than 0")
	}
	need("pod.gpu", op.Pod.GPU)
	need("pod.min_cuda", op.Pod.MinCUDA)
	if op.Pod.DiskGB <= 0 {
		add("operator.yaml: pod.disk_gb must be more than 0")
	}
	need("modal.workspace", op.Modal.Workspace)
	need("modal.gpu", op.Modal.GPU)
	need("ntfy.build_topic", op.Ntfy.BuildTopic)

	for _, e := range op.Access.Emails {
		if !emailPattern.MatchString(e) {
			add("operator.yaml: access.emails: %q is not an email address", e)
		}
	}
	hostOwner := map[string]string{}
	// Input and models buckets may be shared between customers (FCBH groups that train and use the
	// same models); an output bucket never is, in any role.
	type bucketUse struct{ customer, word string }
	bucketUses := map[string][]bucketUse{}
	endpointOwner := map[string]string{}
	environmentOwner := map[string]string{}
	claim := func(owners map[string]string, what, value, cust string) {
		if value == "" {
			return
		}
		if other, ok := owners[value]; ok && other != cust {
			add("%s %s is in both %s.yaml and %s.yaml", what, value, other, cust)
			return
		}
		owners[value] = cust
	}
	for _, cust := range c.Customers {
		file := cust.File
		name := strings.TrimSuffix(file, ".yaml")
		if cust.Customer != name {
			add("%s: customer is %q; it must match the file name", file, cust.Customer)
		}
		if !namePattern.MatchString(name) {
			add("%s: a customer name is lower case letters, digits and _, starting with a letter", file)
		}
		if cust.Image == "" {
			add("%s: image is missing", file)
		} else if !tagPattern.MatchString(cust.Image) {
			add("%s: image %q is not a Docker tag", file, cust.Image)
		}
		if len(cust.Hostnames) == 0 {
			add("%s: hostnames is empty", file)
		}
		for _, h := range cust.Hostnames {
			if problem := checkHostname(file, h); problem != "" {
				add("%s", problem)
			}
			claim(hostOwner, "hostname", h, name)
		}
		for word, b := range map[string]string{"input": cust.Buckets.Input, "output": cust.Buckets.Output, "models": cust.Buckets.Models} {
			if b == "" {
				add("%s: buckets.%s is missing", file, word)
			}
			if b != "" && !slices.Contains(bucketUses[b], bucketUse{name, word}) {
				bucketUses[b] = append(bucketUses[b], bucketUse{name, word})
			}
		}
		for _, e := range cust.Access.Emails {
			if !emailPattern.MatchString(e) {
				add("%s: access.emails: %q is not an email address", file, e)
			}
		}
		for _, d := range cust.Access.EmailDomains {
			if !domainPattern.MatchString(d) {
				add("%s: access.email_domains: %q is not a domain such as example.org", file, d)
			}
		}
		if len(cust.Access.IdPGroups) > 0 {
			add("%s: access.idp_groups is not supported yet (it needs the customer's identity provider in Zero Trust); use emails or email_domains", file)
		}
		if len(cust.Platforms) == 0 {
			add("%s: platforms is empty", file)
		}
		for _, p := range cust.Platforms {
			switch p {
			case "runpod", "pod":
				if cust.RunPod.Endpoint == "" {
					add("%s: platform %s needs runpod.endpoint", file, p)
				}
			case "modal":
				if cust.Modal.Environment == "" || cust.Modal.SubmitURL == "" {
					add("%s: platform modal needs modal.environment and modal.submit_url", file)
				}
			default:
				add("%s: platform %q is not one of %v", file, p, knownPlatforms)
			}
		}
		claim(endpointOwner, "RunPod endpoint", cust.RunPod.Endpoint, name)
		claim(environmentOwner, "Modal environment", cust.Modal.Environment, name)
	}
	for b, uses := range bucketUses {
		for _, out := range uses {
			if out.word != "output" {
				continue
			}
			for _, other := range uses {
				if other.customer != out.customer {
					add("bucket %s is %s.yaml's output bucket and %s.yaml's %s bucket; an output bucket is never shared", b, out.customer, other.customer, other.word)
				}
			}
		}
	}
	if len(c.Customers) == 0 {
		add("customers/ has no customer files; at least dev.yaml is needed")
	}
	slices.Sort(problems)
	return problems
}
