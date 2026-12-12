package secret

import (
	"os"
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

// promptToStore asks on the terminal for the value of name, twice and without echoing it, and
// saves it as the login Keychain item whose service is name, replacing any item already there.
// security prompts itself, so the value never passes through this program.
func promptToStore(name string) error {
	cmd := exec.Command("/usr/bin/security", "add-generic-password", "-U", "-a", os.Getenv("USER"), "-s", name, "-w")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}
