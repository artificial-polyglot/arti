// arti_secret prints one of arti's secrets, so that shell and Python scripts find secrets the
// same way the Go code does (see package secret): from an environment variable if one is set,
// otherwise from the credential store (the macOS Keychain or Windows Credential Manager).
//
// Usage:
//
//	go -C "$GOPROJ" run ./utility/secret/arti_secret NAME
//
// NAME must be one of secret.Names.  The value goes to standard output; capture it, never let it
// reach a terminal or log.  The command exits with status 1, printing nothing on standard output,
// if NAME is unknown or the secret is not found.
package main

import (
	"fmt"
	"os"
	"slices"

	"github.com/artificial-polyglot/arti/utility/secret"
)

func main() {
	if len(os.Args) != 2 {
		_, _ = fmt.Fprintln(os.Stderr, "usage: arti_secret NAME")
		os.Exit(1)
	}
	name := os.Args[1]
	if !slices.Contains(secret.Names, name) {
		_, _ = fmt.Fprintf(os.Stderr, "arti_secret: %s is not one of arti's secrets: %v\n", name, secret.Names)
		os.Exit(1)
	}
	value := secret.Get(name)
	if value == "" {
		_, _ = fmt.Fprintf(os.Stderr, "arti_secret: %s is in neither the environment nor the credential store\n", name)
		os.Exit(1)
	}
	fmt.Println(value)
}
