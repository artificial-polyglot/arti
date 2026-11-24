package secret

import (
	"testing"
)

// An environment variable wins, so RunPod and other hosts keep working unchanged.
func TestGetPrefersEnvironment(t *testing.T) {
	t.Setenv("ARTI_SECRET_TEST", "from-env")
	if got := Get("ARTI_SECRET_TEST"); got != "from-env" {
		t.Errorf("Get = %q, want from-env", got)
	}
}

// A secret in neither place is "", as os.Getenv was, so callers' missing-key checks still work.
func TestGetMissing(t *testing.T) {
	if got := Get("ARTI_SECRET_TEST_NOT_IN_KEYCHAIN"); got != "" {
		t.Errorf("Get = %q, want empty", got)
	}
}
