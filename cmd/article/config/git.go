package config

import (
	"fmt"
	"os/exec"
	"strings"
)

// Uncommitted lists the tracked files in the configuration folder with uncommitted changes
// (untracked files, such as an editor's folder, are ignored).  It is an error if the folder is
// not in a git repository.
func (c *Config) Uncommitted(paths ...string) ([]string, error) {
	args := append([]string{"-C", c.Dir, "status", "--porcelain", "--untracked-files=no", "--"}, paths...)
	out, err := exec.Command("git", args...).Output()
	if err != nil {
		return nil, fmt.Errorf("%s is not a git repository (git status: %w)", c.Dir, err)
	}
	var files []string
	for _, line := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		if len(line) > 3 {
			files = append(files, line[3:])
		}
	}
	return files, nil
}

// Commit commits the one file path (relative to the folder) with message.  It does not push.
func (c *Config) Commit(path, message string) error {
	out, err := exec.Command("git", "-C", c.Dir, "commit", "-m", message, "--", path).CombinedOutput()
	if err != nil {
		return fmt.Errorf("git commit in %s: %w\n%s", c.Dir, err, out)
	}
	return nil
}

// Head is the folder's current commit, short form.
func (c *Config) Head() (string, error) {
	out, err := exec.Command("git", "-C", c.Dir, "rev-parse", "--short", "HEAD").Output()
	return strings.TrimSpace(string(out)), err
}
