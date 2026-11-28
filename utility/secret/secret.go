// Package secret gives arti's Go code its API keys and passwords without keeping them in the
// shell environment.
//
// Get looks first for an environment variable of the secret's name.  That is how RunPod (and any
// other host the Docker image moves to) supplies secrets, so the image needs no change.  On the
// Mac, where the keys used to be exported from ~/.zprofile to every program, Get instead reads
// the macOS login Keychain item whose service name is the secret's name.  Add one with:
//
//	security add-generic-password -a "$USER" -s S3_SECRET_ACCESS_KEY -w
//
// It asks for the value without echoing it.  Reads are silent by choice: adding -T "" would make
// macOS ask before every read, and go test, which runs each package as a newly built program,
// would then ask once per package on every run.
//
// Each secret is read once per process and kept in memory.
//
// Shell and Python scripts get a secret from the arti_secret command in this package's
// arti_secret folder, so they share this lookup:
//
//	token=$(go -C "$GOPROJ" run ./utility/secret/arti_secret NTFY_API_TOKEN)
package secret

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
)

// The names of arti's secrets, and of the settings kept with them (S3_ENDPOINT_URL, S3_REGION and
// the SMTP host, port and sender), all held in the Keychain on the Mac.
const (
	S3AccessKeyID      = "S3_ACCESS_KEY_ID"
	S3SecretAccessKey  = "S3_SECRET_ACCESS_KEY"
	S3Region           = "S3_REGION"
	S3EndpointURL      = "S3_ENDPOINT_URL"
	NtfyAPIToken       = "NTFY_API_TOKEN"
	SMTPSenderEmail    = "SMTP_SENDER_EMAIL"
	SMTPHostName       = "SMTP_HOST_NAME"
	SMTPHostPort       = "SMTP_HOST_PORT"
	SMTPPassword       = "SMTP_PASSWORD"
	FCBHDBPKey         = "FCBH_DBP_KEY"
	RunPodAPIKey       = "RUNPOD_API_KEY"
	CloudFlareAPIToken = "CLOUDFLARE_API_TOKEN"
	ModalTokenID       = "MODAL_TOKEN_ID"     // used by cmd/dispatch/modal/run_modal.sh
	ModalTokenSecret   = "MODAL_TOKEN_SECRET" // used by cmd/dispatch/modal/run_modal.sh
	DockerHubToken     = "DOCKERHUB_TOKEN"
)

// Names lists every secret above.  The arti_secret command gives out only these.
var Names = []string{S3AccessKeyID, S3SecretAccessKey, S3Region, S3EndpointURL,
	NtfyAPIToken, SMTPSenderEmail, SMTPHostName, SMTPHostPort, SMTPPassword,
	FCBHDBPKey, RunPodAPIKey, CloudFlareAPIToken, ModalTokenID, ModalTokenSecret, DockerHubToken}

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
