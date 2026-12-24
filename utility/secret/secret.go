// Package secret gives arti's Go code its API keys and passwords without keeping them in the
// shell environment.
//
// Get looks first for an environment variable of the secret's name.  That is how RunPod (and any
// other host the Docker image moves to) supplies secrets, so the image needs no change.  Otherwise
// Get reads the operating system's own credential store, where each secret is an item named after
// it (see fromStore in store_*.go):
//
// macOS: the login Keychain item whose service is the name.  Add one with
//
//	security add-generic-password -a "$USER" -s S3_SECRET_ACCESS_KEY -w
//
// It asks for the value without echoing it.  Reads are silent by choice: adding -T "" would make
// macOS ask before every read, and go test, which runs each package as a newly built program,
// would then ask once per package on every run.
//
// Windows: the Credential Manager generic credential (Windows Credentials, Generic Credentials)
// whose address is the name.  Add one with
//
//	cmdkey /generic:S3_SECRET_ACCESS_KEY /user:arti /pass
//
// which asks for the value without echoing it; the user name is not used.
//
// Elsewhere, such as Linux, there is no store and only the environment is read.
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
	"sync"
)

// The names of arti's secrets, and of the settings kept with them (S3_ENDPOINT_URL, S3_REGION and
// the SMTP host, port, sender and username), all held in the credential store on a Mac or Windows PC.
const (
	S3AccessKeyID      = "S3_ACCESS_KEY_ID"
	S3SecretAccessKey  = "S3_SECRET_ACCESS_KEY"
	S3Region           = "S3_REGION"
	S3EndpointURL      = "S3_ENDPOINT_URL"
	NtfyAPIToken       = "NTFY_API_TOKEN"
	SMTPSenderEmail    = "SMTP_SENDER_EMAIL"
	SMTPHostName       = "SMTP_HOST_NAME"
	SMTPHostPort       = "SMTP_HOST_PORT"
	SMTPUsername       = "SMTP_USERNAME" // if absent, the sender's address is the username
	SMTPPassword       = "SMTP_PASSWORD"
	FCBHDBPKey         = "FCBH_DBP_KEY"
	runPodAPIKey       = "RUNPOD_API_KEY"
	cloudFlareAPIToken = "CLOUDFLARE_API_TOKEN"
	modalTokenID       = "MODAL_TOKEN_ID"     // used by cmd/dispatch/modal/run_modal.sh
	modalTokenSecret   = "MODAL_TOKEN_SECRET" // used by cmd/dispatch/modal/run_modal.sh
	dockerHubToken     = "DOCKERHUB_TOKEN"
	modalKey           = "MODAL_KEY"    // Proxy key use to submit jobs to modal.com
	modalSecret        = "MODAL_SECRET" // Proxy key use to submit jobs to modal.com
)

// Names lists every secret above.  The arti_secret command gives out only these.
var Names = []string{S3AccessKeyID, S3SecretAccessKey, S3Region, S3EndpointURL,
	NtfyAPIToken, SMTPSenderEmail, SMTPHostName, SMTPHostPort, SMTPUsername, SMTPPassword,
	FCBHDBPKey, runPodAPIKey, cloudFlareAPIToken, modalTokenID, modalTokenSecret, dockerHubToken,
	modalKey, modalSecret}

var (
	mu    sync.Mutex
	cache = map[string]string{}
)

// Get returns the secret called name, or "" if neither the environment nor the credential store
// has it.
func Get(name string) string {
	if value, ok := os.LookupEnv(name); ok && value != "" {
		return value
	}
	mu.Lock()
	defer mu.Unlock()
	if value, ok := cache[name]; ok {
		return value
	}
	value := fromStore(name)
	cache[name] = value
	return value
}

// Prompt asks on the terminal for the value of the secret called name and saves it in the
// credential store, replacing any value there.  The value is read by the operating system's own
// tool (security on macOS, cmdkey on Windows), never echoed, and never seen by this program.
func Prompt(name string) error {
	if err := promptToStore(name); err != nil {
		return err
	}
	mu.Lock()
	delete(cache, name)
	mu.Unlock()
	return nil
}
