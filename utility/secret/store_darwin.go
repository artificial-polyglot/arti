package secret

import (
	"os/exec"
	"strings"
)

// fromStore reads the login Keychain item whose service is name.  It returns "" when the item
// does not exist, or when the reader declines macOS's request to allow it.
func fromStore(name string) string {
	out, err := exec.Command("/usr/bin/security", "find-generic-password", "-s", name, "-w").Output()
	if err != nil {
		return ""
	}
	return strings.TrimRight(string(out), "\n")
}
