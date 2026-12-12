package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/artificial-polyglot/arti/cmd/article/config"
	"github.com/artificial-polyglot/arti/utility/secret"
)

// sharedSecrets are the operator's secrets every customer's container gets (SPEC.md O4, O5).
var sharedSecrets = []string{
	"S3_ACCESS_KEY_ID", "S3_SECRET_ACCESS_KEY", "NTFY_API_TOKEN",
	"SMTP_PASSWORD", "SMTP_SENDER_EMAIL", "SMTP_HOST_NAME", "SMTP_HOST_PORT",
}

// imageSet installs an image tag for each customer, or the one given by --customer: on RunPod the
// secrets, the endpoint's image and environment, and a restart of its workers; on Modal the
// arti secret and a deploy (SPEC.md 3.6).  With no tag, it installs operator.yaml's docker.image.
func imageSet(opt options, args []string) error {
	if len(args) > 1 {
		return errors.New("usage: article image set [vX.Y.Z]")
	}
	cfg, err := loadChecked(opt)
	if err != nil {
		return err
	}
	tag := cfg.Operator.Docker.Image
	if len(args) == 1 {
		tag = args[0]
		if !config.VersionPattern.MatchString(tag) {
			return fmt.Errorf("%q is not a version like v0.1.164", tag)
		}
		if tag != cfg.Operator.Docker.Image {
			fmt.Printf("note: installing %s, not operator.yaml's %s\n", tag, cfg.Operator.Docker.Image)
		}
	}
	image := cfg.Operator.Docker.Repository + ":" + tag
	found, err := hubTagExists(cfg.Operator.Docker.Repository, tag, secret.Get("DOCKERHUB_TOKEN"))
	if err != nil {
		return fmt.Errorf("could not look up %s on Docker Hub: %w", image, err)
	}
	if !found {
		return errors.New("not on Docker Hub: " + image)
	}

	customers := cfg.Customers
	if opt.customer != "" {
		i := slices.IndexFunc(customers, func(c config.Customer) bool { return c.Customer == opt.customer })
		if i < 0 {
			return errors.New("no customer " + opt.customer + " in arti_config/customers")
		}
		customers = customers[i : i+1]
	}

	// Every value is read before anything is changed, so a missing secret stops the whole run.
	shared := map[string]string{}
	var missing []string
	for _, name := range sharedSecrets {
		if shared[name] = secret.Get(name); shared[name] == "" {
			missing = append(missing, name)
		}
	}
	dbpKeys := map[string]string{}
	for _, c := range customers {
		name := c.Customer + "/FCBH_DBP_KEY"
		if dbpKeys[c.Customer] = secret.Get(name); dbpKeys[c.Customer] == "" {
			missing = append(missing, name+" (article secret set --customer "+c.Customer+" FCBH_DBP_KEY)")
		}
	}
	if len(missing) > 0 {
		return errors.New("missing from the credential store: " + strings.Join(missing, ", "))
	}

	var notes []string
	for _, c := range customers {
		fmt.Printf("customer %s: installing %s\n", c.Customer, image)
		if slices.Contains(c.Platforms, "runpod") || slices.Contains(c.Platforms, "pod") {
			note, err := runpodInstall(cfg, c, image, shared, dbpKeys[c.Customer])
			if err != nil {
				return fmt.Errorf("customer %s, RunPod: %w", c.Customer, err)
			}
			if note != "" {
				notes = append(notes, c.Customer+": "+note)
			}
		}
		if slices.Contains(c.Platforms, "modal") {
			if err := modalInstall(cfg, c, image, shared, dbpKeys[c.Customer]); err != nil {
				return fmt.Errorf("customer %s, Modal: %w", c.Customer, err)
			}
		}
	}
	for _, note := range notes {
		fmt.Println("note:", note)
	}
	return nil
}

// containerEnv is the environment every customer's container gets, with values (Modal's arti
// secret), or with RunPod secret references for the secret ones (the endpoint's environment).
func containerEnv(cfg *config.Config, c config.Customer, shared map[string]string, dbpKey string, references bool) map[string]string {
	env := map[string]string{
		"S3_ENDPOINT_URL": cfg.Operator.Storage.Endpoint,
		"S3_REGION":       cfg.Operator.Storage.Region,
	}
	for _, name := range sharedSecrets {
		if references {
			env[name] = runpodSecretRef(name)
		} else {
			env[name] = shared[name]
		}
	}
	if references {
		env["FCBH_DBP_KEY"] = runpodSecretRef(runpodCustomerSecret(c.Customer))
	} else {
		env["FCBH_DBP_KEY"] = dbpKey
	}
	return env
}
