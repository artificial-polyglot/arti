package main

import (
	"fmt"
	"strings"

	"github.com/artificial-polyglot/arti/utility/secret"
)

// configCheck validates the files and checks what stage 1 can: the secrets build uses, the image
// tag on Docker Hub, and whether arti_config has uncommitted changes.  It changes nothing.
func configCheck(opt options) error {
	cfg, err := loadConfig(opt)
	if err != nil {
		return err
	}
	fmt.Println("config:", cfg.Dir)
	problems := cfg.Check()

	if secret.Get("NTFY_API_TOKEN") == "" {
		problems = append(problems, "secret NTFY_API_TOKEN is not in the credential store (build posts to ntfy with it)")
	}
	if secret.Get("DOCKERHUB_TOKEN") == "" {
		fmt.Println("note: DOCKERHUB_TOKEN is not in the credential store; build will use docker's own login")
	}
	// Each customer's image, and the last build, must be on Docker Hub.
	tags := map[string]string{}
	if cfg.Operator.Docker.Latest != "" {
		tags[cfg.Operator.Docker.Latest] = "operator.yaml docker.latest"
	}
	for _, c := range cfg.Customers {
		if c.Image != "" {
			tags[c.Image] = c.File + " image"
		}
	}
	if cfg.Operator.Docker.Repository != "" {
		for tag, where := range tags {
			exists, err := hubTagExists(cfg.Operator.Docker.Repository, tag, secret.Get("DOCKERHUB_TOKEN"))
			switch {
			case err != nil:
				problems = append(problems, "could not check Docker Hub: "+err.Error())
			case !exists:
				problems = append(problems, fmt.Sprintf("%s %s is not on Docker Hub in %s", where, tag, cfg.Operator.Docker.Repository))
			}
		}
	}
	for _, w := range workers {
		for _, name := range w.secrets {
			if secret.Get(name) == "" {
				problems = append(problems, fmt.Sprintf("secret %s is not in the credential store (the %s Worker reads it)", name, w.name))
			}
		}
	}
	// image set writes these into every customer's RunPod and Modal containers.
	for _, name := range append(sharedSecrets, "RUNPOD_API_KEY", "MODAL_TOKEN_ID", "MODAL_TOKEN_SECRET") {
		if secret.Get(name) == "" {
			problems = append(problems, fmt.Sprintf("secret %s is not in the credential store (image set uses it)", name))
		}
	}
	for _, c := range cfg.Customers {
		if secret.Get(c.Customer+"/FCBH_DBP_KEY") == "" {
			problems = append(problems, fmt.Sprintf("secret %s/FCBH_DBP_KEY is not in the credential store; "+
				"set it with article secret set FCBH_DBP_KEY --customer %s", c.Customer, c.Customer))
		}
	}
	// The Workers read storage.endpoint; arti's own tools read S3_ENDPOINT_URL.  Compared without
	// printing either, since the endpoint names the account.
	if ep := secret.Get("S3_ENDPOINT_URL"); ep != "" && strings.TrimRight(ep, "/") != strings.TrimRight(cfg.Operator.Storage.Endpoint, "/") {
		problems = append(problems, "storage.endpoint differs from the S3_ENDPOINT_URL secret that arti's tools use")
	}
	if drift, err := kvDrift(cfg); err != nil {
		problems = append(problems, "could not read Workers KV: "+err.Error())
	} else {
		problems = append(problems, drift...)
	}
	if drift, notes, err := accessDrift(cfg); err != nil {
		problems = append(problems, "could not read Cloudflare Access: "+err.Error())
	} else {
		problems = append(problems, drift...)
		for _, n := range notes {
			fmt.Println("note:", n)
		}
	}
	problems = append(problems, corsDrift(cfg)...)
	if files, err := cfg.Uncommitted(); err != nil {
		problems = append(problems, err.Error())
	} else if len(files) > 0 {
		fmt.Println("note: arti_config has uncommitted changes:", strings.Join(files, ", "))
	}

	for _, p := range problems {
		fmt.Println("problem:", p)
	}
	if len(problems) > 0 {
		return fmt.Errorf("%d problems", len(problems))
	}
	fmt.Println("ok (the files, secrets, image tag, KV, Access and the input buckets' CORS rules; Worker secrets can't be read back, and deployed Workers are not compared)")
	return nil
}
