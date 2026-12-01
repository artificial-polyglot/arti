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

// A Windows credential's value may be UTF-16LE (cmdkey, the Credential Manager window) or UTF-8.
func TestDecodeCredentialBlob(t *testing.T) {
	tests := []struct {
		name string
		blob []byte
		want string
	}{
		{"utf16le", []byte{'t', 0, 'k', 0, '_', 0, '1', 0}, "tk_1"},
		{"utf16le with trailing nul", []byte{'a', 0, 'b', 0, 0, 0}, "ab"},
		{"utf8 even length", []byte("tk_1"), "tk_1"},
		{"utf8 odd length", []byte("abc"), "abc"},
		{"utf8 with newline", []byte("abc\r\n"), "abc"},
		{"empty", []byte{}, ""},
	}
	for _, tt := range tests {
		if got := decodeCredentialBlob(tt.blob); got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}
}
