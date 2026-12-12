package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/artificial-polyglot/arti/utility/secret"
)

var httpClient = &http.Client{Timeout: 30 * time.Second}

const (
	registryAuthURL = "https://auth.docker.io/token"
	registryURL     = "https://registry-1.docker.io/v2/"
)

// registryToken asks Docker Hub's auth service for a registry token for repository with the
// actions in scope ("pull" or "push,pull").  It logs in as the repository's namespace with
// hubToken (DOCKERHUB_TOKEN) if it is not empty, so private repositories work; otherwise it asks
// anonymously.
// It returns the token and the actions Docker Hub granted.
func registryToken(repository, scope, hubToken string) (string, []string, error) {
	namespace, _, ok := strings.Cut(repository, "/")
	if !ok {
		return "", nil, errors.New("repository " + repository + " is not namespace/name")
	}
	token, actions, err := registryLogin(repository, scope, namespace, hubToken)
	if err != nil {
		return "", nil, errors.New("Docker Hub refused DOCKERHUB_TOKEN: " + err.Error())
	}
	return token, actions, nil
}

// registryLogin is registryToken with any login: anonymous when password is empty.
func registryLogin(repository, scope, username, password string) (string, []string, error) {
	q := url.Values{"service": {"registry.docker.io"}, "scope": {"repository:" + repository + ":" + scope}}
	req, err := http.NewRequest(http.MethodGet, registryAuthURL+"?"+q.Encode(), nil)
	if err != nil {
		return "", nil, err
	}
	if password != "" {
		req.SetBasicAuth(username, password)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", nil, err
	}
	defer resp.Body.Close()
	var body struct {
		Token   string `json:"token"`
		Details string `json:"details"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&body)
	if resp.StatusCode != http.StatusOK || body.Token == "" {
		detail := body.Details
		if detail == "" {
			detail = resp.Status
		}
		return "", nil, errors.New(detail)
	}
	return body.Token, grantedActions(body.Token, repository), nil
}

// grantedActions reads the actions on repository from the registry token's claims.  The token is
// a JWT; only its payload is decoded, and its signature is not checked, because the answer is used
// only to explain a refusal early.
func grantedActions(token, repository string) []string {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil
	}
	var claims struct {
		Access []struct {
			Name    string   `json:"name"`
			Actions []string `json:"actions"`
		} `json:"access"`
	}
	if json.Unmarshal(payload, &claims) != nil {
		return nil
	}
	for _, a := range claims.Access {
		if a.Name == repository {
			return a.Actions
		}
	}
	return nil
}

// hubTagExists asks the registry whether repository has tag.  A private repository needs
// DOCKERHUB_TOKEN (read-only is enough).
func hubTagExists(repository, tag, hubToken string) (bool, error) {
	token, actions, err := registryToken(repository, "pull", hubToken)
	if err != nil {
		return false, err
	}
	if !slices.Contains(actions, "pull") {
		return false, fmt.Errorf("no read access to %s: a private repository needs DOCKERHUB_TOKEN", repository)
	}
	req, err := http.NewRequest(http.MethodHead, registryURL+repository+"/manifests/"+url.PathEscape(tag), nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", strings.Join([]string{
		"application/vnd.oci.image.index.v1+json",
		"application/vnd.docker.distribution.manifest.list.v2+json",
		"application/vnd.oci.image.manifest.v1+json",
		"application/vnd.docker.distribution.manifest.v2+json",
	}, ", "))
	resp, err := httpClient.Do(req)
	if err != nil {
		return false, err
	}
	resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		return true, nil
	case http.StatusNotFound:
		return false, nil
	}
	return false, fmt.Errorf("Docker Hub answered %s for %s:%s", resp.Status, repository, tag)
}

// checkPushAccess fails unless DOCKERHUB_TOKEN may push to repository, so build stops before
// building rather than at the push.  Without the token it checks nothing: build then uses
// docker's own stored login.
func checkPushAccess(repository string) error {
	hubToken := secret.Get("DOCKERHUB_TOKEN")
	if hubToken == "" {
		return nil
	}
	_, actions, err := registryToken(repository, "push,pull", hubToken)
	if err != nil {
		return fmt.Errorf("%w; DOCKERHUB_TOKEN needs Read & Write access", err)
	}
	if !slices.Contains(actions, "push") {
		return fmt.Errorf("DOCKERHUB_TOKEN may not push to %s (granted: %v); it needs Read & Write access", repository, actions)
	}
	return nil
}
