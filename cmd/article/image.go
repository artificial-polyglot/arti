package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/artificial-polyglot/arti/cmd/article/config"
	"github.com/artificial-polyglot/arti/utility/secret"
)

// sharedSecrets are the operator's secrets every customer's container gets (SPEC.md O4, O5).
var sharedSecrets = []string{
	"S3_ACCESS_KEY_ID", "S3_SECRET_ACCESS_KEY", "NTFY_API_TOKEN",
	"SMTP_USERNAME", "SMTP_PASSWORD", "SMTP_SENDER_EMAIL", "SMTP_HOST_NAME", "SMTP_HOST_PORT",
}

// imageSet installs each customer's image, or only the one given by --customer: on RunPod the
// secrets, the endpoint's image and environment, and a restart of its workers; on Modal the
// arti secret and a deploy (SPEC.md 3.6).  Each customer runs its own tag (its file's image), so
// dev, staging and production can differ.  A tag on the command line needs --customer; it is
// installed, then written to that customer's file and committed in arti_config.
func imageSet(opt options, args []string) error {
	if len(args) > 1 {
		return errors.New("usage: article image set [vX.Y.Z] [--customer NAME]")
	}
	newTag := ""
	if len(args) == 1 {
		newTag = args[0]
		if !config.VersionPattern.MatchString(newTag) {
			return fmt.Errorf("%q is not a version like v0.1.164", newTag)
		}
		if opt.customer == "" {
			return errors.New("a tag changes one customer's image: give --customer NAME")
		}
	}
	cfg, err := loadChecked(opt)
	if err != nil {
		return err
	}
	repository := cfg.Operator.Docker.Repository

	customers := slices.Clone(cfg.Customers)
	if opt.customer != "" {
		i := slices.IndexFunc(customers, func(c config.Customer) bool { return c.Customer == opt.customer })
		if i < 0 {
			return errors.New("no customer " + opt.customer + " in arti_config/customers")
		}
		customers = customers[i : i+1]
		if newTag != "" && newTag != customers[0].Image {
			fmt.Printf("customer %s: changing image %s to %s\n", opt.customer, customers[0].Image, newTag)
			customers[0].Image = newTag
		}
	}
	checked := map[string]bool{}
	for _, c := range customers {
		if checked[c.Image] {
			continue
		}
		found, err := hubTagExists(repository, c.Image, secret.Get("DOCKERHUB_TOKEN"))
		if err != nil {
			return fmt.Errorf("could not look up %s:%s on Docker Hub: %w", repository, c.Image, err)
		}
		if !found {
			return fmt.Errorf("not on Docker Hub: %s:%s", repository, c.Image)
		}
		checked[c.Image] = true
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
			missing = append(missing, name+" (article secret set FCBH_DBP_KEY --customer "+c.Customer+")")
		}
	}
	if len(missing) > 0 {
		return errors.New("missing from the credential store: " + strings.Join(missing, ", "))
	}

	var notes []string
	for _, c := range customers {
		image := repository + ":" + c.Image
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
	if newTag != "" && recordImage(cfg, opt.customer, newTag) {
		// The run Worker reads the customer's image from KV (to know whether a Modal job's image
		// takes a run section), so the new tag is pushed at once.
		if err := configPush(opt); err != nil {
			return fmt.Errorf("installed and committed, but config push failed (run it again): %w", err)
		}
	} else if newTag != "" {
		fmt.Println("run article config push once customers/" + opt.customer + ".yaml is committed")
	}
	return nil
}

// recordImage writes tag as the customer's image in its file, and commits that file in
// arti_config unless it already had other changes; it says whether it committed.  The image is
// installed by now, so a failure is reported, not returned.
func recordImage(cfg *config.Config, customer, tag string) bool {
	path := config.CustomerPath(customer)
	dirty, err := cfg.Uncommitted(path)
	if err == nil {
		err = config.SetValue(filepath.Join(cfg.Dir, path), tag, "image")
	}
	switch {
	case err != nil:
		fmt.Fprintf(os.Stderr, "installed, but could not set image in %s: %v\n", path, err)
	case len(dirty) > 0:
		fmt.Printf("image is now %s in %s; not committed, because the file had other changes\n", tag, path)
	default:
		if err := cfg.Commit(path, customer+" image "+tag); err != nil {
			fmt.Fprintf(os.Stderr, "image is now %s in %s, but the commit failed: %v\n", tag, path, err)
		} else {
			fmt.Printf("image is now %s in %s, committed in arti_config (not pushed to git)\n", tag, path)
			return true
		}
	}
	return false
}

// containerEnv is the environment every customer's container gets, with values (Modal's arti
// secret), or with RunPod secret references for the secret ones (the endpoint's environment).
func containerEnv(cfg *config.Config, c config.Customer, shared map[string]string, dbpKey string, references bool) map[string]string {
	env := map[string]string{
		"S3_ENDPOINT_URL": cfg.Operator.Storage.Endpoint,
		"S3_REGION":       cfg.Operator.Storage.Region,
	}
	if url := c.ViewURL(); url != "" {
		env["ARTI_VIEW_URL"] = url // courier links to it in its emails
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
