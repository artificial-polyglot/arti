package main

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/artificial-polyglot/arti/cmd/article/config"
	"github.com/artificial-polyglot/arti/utility/secret"
)

// localImage is the name docker build gives the image before it is tagged for Docker Hub.
const localImage = "arti2"

// build builds the image, refuses to push it if it holds secret files, pushes it as
// repository:version, writes version to docker.latest in operator.yaml and commits that change in
// arti_config (SPEC.md section 3.7).  It replaces Docker/build_image.sh.
func build(opt options, version string) error {
	if !config.VersionPattern.MatchString(version) {
		return fmt.Errorf("version %q is not vX.Y.Z", version)
	}
	cfg, err := loadConfig(opt)
	if err != nil {
		return err
	}
	if problems := cfg.Check(); len(problems) > 0 {
		return errors.New("the configuration has problems; run article config check:\n  " + strings.Join(problems, "\n  "))
	}
	dirty, err := cfg.Uncommitted()
	if err != nil {
		return err
	}
	if len(dirty) > 0 && !opt.dirty {
		return fmt.Errorf("arti_config has uncommitted changes (%s); commit them, or give --dirty", strings.Join(dirty, ", "))
	}
	artiDir, err := artiRoot()
	if err != nil {
		return err
	}
	repository := cfg.Operator.Docker.Repository
	remote := repository + ":" + version
	exists, err := hubTagExists(repository, version, secret.Get("DOCKERHUB_TOKEN"))
	if err != nil {
		return fmt.Errorf("could not check Docker Hub: %w", err)
	}
	if exists {
		return fmt.Errorf("%s is already on Docker Hub; choose the next version", remote)
	}
	if err := checkPushAccess(repository); err != nil {
		return err
	}
	topic := cfg.Operator.Ntfy.BuildTopic
	ntfyToken := secret.Get("NTFY_API_TOKEN")
	if ntfyToken == "" {
		fmt.Println("note: NTFY_API_TOKEN is not in the credential store; no build messages will be posted")
	}
	notify := func(message string) {
		fmt.Println("notify:", message)
		if ntfyToken != "" {
			if err := postNtfy(topic, ntfyToken, message); err != nil {
				fmt.Fprintln(os.Stderr, "could not post to ntfy:", err)
			}
		}
	}

	if err := buildAndPush(artiDir, repository, remote, version); err != nil {
		notify("Build " + version + " failed")
		return err
	}

	// Record the tag in arti_config.  The image is already pushed, so a failure here is reported,
	// and the operator sets docker.latest by hand.
	operatorDirty, err := cfg.Uncommitted("operator.yaml")
	if err == nil {
		err = config.SetValue(cfg.OperatorFile(), version, "docker", "latest")
	}
	switch {
	case err != nil:
		fmt.Fprintln(os.Stderr, "pushed, but could not set docker.latest in operator.yaml:", err)
	case len(operatorDirty) > 0:
		fmt.Println("docker.latest is now", version, "in operator.yaml; not committed, because operator.yaml had other changes")
	default:
		if err := cfg.Commit("operator.yaml", "image "+version); err != nil {
			fmt.Fprintln(os.Stderr, "docker.latest is now", version, "in operator.yaml, but the commit failed:", err)
		} else {
			fmt.Println("docker.latest is now", version, "and committed in arti_config (not pushed)")
		}
	}
	fmt.Println("install it with: article image set", version, "--customer NAME")
	notify("Build " + version + " finished")
	return nil
}

// buildAndPush runs docker as Docker/build_image.sh did, with the tag as ARTI_VERSION in the
// image so a run can log which build it is.  It logs in first: docker uses its stored
// login for the base images too, and a stale one fails the build before anything is pushed.
func buildAndPush(artiDir, repository, remote, version string) error {
	if err := dockerLogin(artiDir, repository); err != nil {
		return err
	}
	steps := [][]string{
		{"builder", "prune", "--force"},
		{"build", "--platform", "linux/amd64", "-f", "Docker/Dockerfile", "--build-arg", "ARTI_VERSION=" + version, "-t", localImage, "."},
	}
	for _, args := range steps {
		if err := runDocker(artiDir, nil, args...); err != nil {
			return err
		}
	}
	if err := refuseSecretFiles(); err != nil {
		return err
	}
	if err := runDocker(artiDir, nil, "tag", localImage, remote); err != nil {
		return err
	}
	return runDocker(artiDir, nil, "push", remote)
}

// refuseSecretFiles fails if the built image holds any file named like a secret.  Until
// .dockerignore was added (2026-11-20) every pushed image held README.secret and env.secret, with
// live keys, in a public repository.
func refuseSecretFiles() error {
	out, _ := exec.Command("docker", "run", "--rm", "--platform", "linux/amd64", "--entrypoint", "find", localImage, "/",
		"(", "-path", "/proc", "-o", "-path", "/sys", ")", "-prune", "-o",
		"(", "-name", "*.secret", "-o", "-name", "*.secrets", "-o", "-name", ".env", "-o", "-name", ".env.*", ")", "-print").Output()
	if found := strings.TrimSpace(string(out)); found != "" {
		return errors.New("not pushing: the image holds secret files:\n" + found)
	}
	fmt.Println("no secret files in the image")
	return nil
}

// dockerLogin logs in to Docker Hub as the repository's namespace with DOCKERHUB_TOKEN, passed on
// standard input so it is never in a command line.  Without the token it runs docker login as
// the old script did, which uses docker's stored login or asks for one.
func dockerLogin(artiDir, repository string) error {
	token := secret.Get("DOCKERHUB_TOKEN")
	if token == "" {
		return runDocker(artiDir, nil, "login")
	}
	user, _, _ := strings.Cut(repository, "/")
	return runDocker(artiDir, strings.NewReader(token), "login", "--username", user, "--password-stdin")
}

func runDocker(dir string, stdin *strings.Reader, args ...string) error {
	fmt.Println("+ docker", strings.Join(args, " "))
	cmd := exec.Command("docker", args...)
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if stdin != nil {
		cmd.Stdin = stdin
	} else {
		cmd.Stdin = os.Stdin
	}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("docker %s: %w", args[0], err)
	}
	return nil
}

// artiRoot is the arti checkout holding the current directory; the image is built from it.
func artiRoot() (string, error) {
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	dir := strings.TrimSpace(string(out))
	if err != nil || dir == "" {
		return "", errors.New("run article inside the arti checkout; the image is built from it")
	}
	if _, err := os.Stat(filepath.Join(dir, "Docker", "Dockerfile")); err != nil {
		return "", errors.New(dir + " has no Docker/Dockerfile; run article inside the arti checkout")
	}
	return dir, nil
}

// postNtfy posts message to the ntfy.sh topic.
func postNtfy(topic, token, message string) error {
	req, err := http.NewRequest(http.MethodPost, "https://ntfy.sh/"+topic, strings.NewReader(message))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return errors.New("ntfy answered " + resp.Status)
	}
	return nil
}
