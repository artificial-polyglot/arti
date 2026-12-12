package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/artificial-polyglot/arti/cmd/article/config"
	"github.com/artificial-polyglot/arti/utility/secret"
)

// modalInstall writes the arti secret into the customer's Modal environment and deploys the app
// there with the image (SPEC.md 3.6, O5).
func modalInstall(cfg *config.Config, c config.Customer, image string, shared map[string]string, dbpKey string) error {
	root, err := artiRoot()
	if err != nil {
		return err
	}
	tokenID, tokenSecret := secret.Get("MODAL_TOKEN_ID"), secret.Get("MODAL_TOKEN_SECRET")
	if tokenID == "" || tokenSecret == "" {
		return errors.New("MODAL_TOKEN_ID and MODAL_TOKEN_SECRET must be in the credential store")
	}
	environ := append(os.Environ(), "MODAL_TOKEN_ID="+tokenID, "MODAL_TOKEN_SECRET="+tokenSecret)
	envName := c.Modal.Environment

	if err := modalSecret(environ, envName, "arti", containerEnv(cfg, c, shared, dbpKey, false)); err != nil {
		return err
	}
	fmt.Printf("  Modal secret arti written in environment %s\n", envName)
	if registry := cfg.Operator.Modal.RegistrySecret; registry != "" {
		if err := modalRegistrySecret(environ, envName, registry, cfg.Operator.Docker.Repository); err != nil {
			return err
		}
	}

	deploy := exec.Command("modal", "deploy", "--env", envName, filepath.Join(root, "cmd", "dispatch", "modal", "arti_modal.py"))
	deploy.Env = append(environ,
		"ARTI_IMAGE="+image,
		"ARTI_MODAL_GPU="+cfg.Operator.Modal.GPU,
		"ARTI_REGISTRY_SECRET="+cfg.Operator.Modal.RegistrySecret)
	var out bytes.Buffer
	deploy.Stdout = io.MultiWriter(os.Stdout, &out)
	deploy.Stderr = os.Stderr
	if err := deploy.Run(); err != nil {
		return fmt.Errorf("modal deploy: %w", err)
	}
	if url := submitURL(out.String()); url != "" && url != c.Modal.SubmitURL {
		fmt.Printf("note: the submit URL is %s; put it in customers/%s modal.submit_url\n", url, c.File)
	}
	return nil
}

// modalSecret creates or replaces a Modal secret.  The values go through a file only this user can
// read, removed at once, so they are never on a command line.
func modalSecret(environ []string, envName, name string, values map[string]string) error {
	dir, err := os.MkdirTemp("", "article-modal-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "secret.json")
	data, err := json.Marshal(values)
	if err != nil {
		return err
	}
	if err := os.WriteFile(file, data, 0o600); err != nil {
		return err
	}
	cmd := exec.Command("modal", "secret", "create", "--env", envName, "--force", "--from-json", file, name)
	cmd.Env = environ
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("modal secret create %s: %w: %s", name, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// modalRegistrySecret writes the Docker Hub login secret from REGISTRY_USERNAME and
// REGISTRY_PASSWORD when they are in the credential store; otherwise it checks that the
// environment already has the secret, made in Modal's dashboard.  Stored values are tried on
// Docker Hub first, so a bad login is caught here rather than in Modal's image build.
func modalRegistrySecret(environ []string, envName, name, repository string) error {
	user, password := secret.Get("REGISTRY_USERNAME"), secret.Get("REGISTRY_PASSWORD")
	if user != "" && password != "" {
		if user != strings.TrimSpace(user) || password != strings.TrimSpace(password) {
			return errors.New("REGISTRY_USERNAME or REGISTRY_PASSWORD has spaces or a newline around it; store it again")
		}
		_, actions, err := registryLogin(repository, "pull", user, password)
		if err != nil {
			return fmt.Errorf("Docker Hub refused REGISTRY_USERNAME and REGISTRY_PASSWORD: %w", err)
		}
		if !slices.Contains(actions, "pull") {
			return fmt.Errorf("REGISTRY_USERNAME's token can't pull %s (granted %v)", repository, actions)
		}
		if err := modalSecret(environ, envName, name, map[string]string{"REGISTRY_USERNAME": user, "REGISTRY_PASSWORD": password}); err != nil {
			return err
		}
		fmt.Printf("  Modal secret %s written in environment %s\n", name, envName)
		return nil
	}
	cmd := exec.Command("modal", "secret", "list", "--env", envName, "--json")
	cmd.Env = environ
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("modal secret list: %w", err)
	}
	var list []map[string]any
	if err := json.Unmarshal(out, &list); err != nil {
		return fmt.Errorf("modal secret list: %w", err)
	}
	if !slices.ContainsFunc(list, func(s map[string]any) bool {
		for _, key := range []string{"Name", "name"} {
			if s[key] == name {
				return true
			}
		}
		return false
	}) {
		return fmt.Errorf("Modal environment %s has no secret %s (operator.yaml modal.registry_secret); "+
			"create it in Modal's dashboard, or store REGISTRY_USERNAME and REGISTRY_PASSWORD with article secret set", envName, name)
	}
	fmt.Printf("  Modal secret %s is in environment %s\n", name, envName)
	return nil
}

var submitURLPattern = regexp.MustCompile(`https://\S*-arti-submit\S*\.modal\.run`)

// submitURL finds the submit endpoint's URL in modal deploy's output.
func submitURL(out string) string {
	return submitURLPattern.FindString(out)
}
