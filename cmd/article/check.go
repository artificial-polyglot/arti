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
	if cfg.Operator.Docker.Repository != "" && cfg.Operator.Docker.Image != "" {
		exists, err := hubTagExists(cfg.Operator.Docker.Repository, cfg.Operator.Docker.Image, secret.Get("DOCKERHUB_TOKEN"))
		switch {
		case err != nil:
			problems = append(problems, "could not check Docker Hub: "+err.Error())
		case !exists:
			problems = append(problems, fmt.Sprintf("docker.image %s is not on Docker Hub in %s",
				cfg.Operator.Docker.Image, cfg.Operator.Docker.Repository))
		}
	}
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
	fmt.Println("ok (stage 1 checks: the files, build's secrets, the image tag)")
	return nil
}
