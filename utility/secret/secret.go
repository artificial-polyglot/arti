// Package secret gives arti's Go code its API keys and passwords without keeping them in the
// shell environment.
//
// Get looks first for an environment variable of the secret's name.  That is how RunPod (and any
// other host the Docker image moves to) supplies secrets, so the image needs no change.  On the
// Mac, where the keys used to be exported from ~/.zprofile to every program, Get instead reads
// the macOS login Keychain item whose service name is the secret's name.  Add one with:
//
//	security add-generic-password -a "$USER" -s S3_SECRET_ACCESS_KEY -T "" -w
//
// It asks for the value without echoing it.  -T "" makes macOS ask before any program reads
// the item; without it, reads by the security command are silent.
//
// Each secret is read once per process and kept in memory.
package secret

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
)

// The names of arti's secrets.  Only these belong in the Keychain; other settings, such as
// S3_ENDPOINT_URL and SMTP_HOST_NAME, stay ordinary environment variables.
const (
	S3AccessKeyID     = "S3_ACCESS_KEY_ID"
	S3SecretAccessKey = "S3_SECRET_ACCESS_KEY"
	NtfyAPIToken      = "NTFY_API_TOKEN"
	SMTPPassword      = "SMTP_PASSWORD"
	FCBHDBPKey        = "FCBH_DBP_KEY"
	RunPodAPIKey      = "RUNNING_PHESANT"
)

var (
	mu    sync.Mutex
	cache = map[string]string{}
)

// Get returns the secret called name, or "" if neither the environment nor the Keychain has it.
func Get(name string) string {
	if value, ok := os.LookupEnv(name); ok && value != "" {
		return value
	}
	mu.Lock()
	defer mu.Unlock()
	if value, ok := cache[name]; ok {
		return value
	}
	value := fromKeychain(name)
	cache[name] = value
	return value
}

// fromKeychain reads the login Keychain item whose service is name.  It returns "" off macOS,
// when the item does not exist, or when the reader declines macOS's request to allow it.
func fromKeychain(name string) string {
	if runtime.GOOS != "darwin" {
		return ""
	}
	out, err := exec.Command("/usr/bin/security", "find-generic-password", "-s", name, "-w").Output()
	if err != nil {
		return ""
	}
	return strings.TrimRight(string(out), "\n")
}
