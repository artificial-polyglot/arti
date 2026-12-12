package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"

	"github.com/artificial-polyglot/arti/cmd/article/config"
)

// wrangler runs the wrangler command for the operator's Cloudflare account, using wrangler's
// own login.  stdin may be nil.  When capture is true the output is returned instead of shown.
func wrangler(cfg *config.Config, dir string, stdin io.Reader, capture bool, args ...string) (string, error) {
	cmd := exec.Command("wrangler", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CLOUDFLARE_ACCOUNT_ID="+cfg.Operator.Cloudflare.AccountID, "WRANGLER_SEND_METRICS=false")
	cmd.Stdin = stdin
	var out, errOut bytes.Buffer
	if capture {
		cmd.Stdout, cmd.Stderr = &out, &errOut
	} else {
		fmt.Println("+ wrangler", strings.Join(args, " "))
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	}
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("wrangler %s: %w%s", strings.Join(args[:min(3, len(args))], " "), err, wranglerError(errOut.String()))
	}
	return out.String(), nil
}

var ansi = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// wranglerError keeps the lines of wrangler's error output that say what failed (its ERROR line
// and the API request), dropping the HTML pages and log notices it also prints.
func wranglerError(out string) string {
	var keep []string
	for _, line := range strings.Split(ansi.ReplaceAllString(out, ""), "\n") {
		line = strings.TrimSpace(line)
		if strings.Contains(line, "ERROR") || strings.Contains(line, " -> ") {
			keep = append(keep, line)
		}
	}
	if len(keep) == 0 {
		return ""
	}
	return ": " + strings.Join(keep, "; ")
}
