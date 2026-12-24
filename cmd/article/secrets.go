package main

import (
	"errors"
	"fmt"
	"slices"

	"github.com/artificial-polyglot/arti/utility/secret"
)

// operatorSecrets are the operator's secrets in SPEC.md section 2.4, with the names arti uses
// today that the spec renames (MODAL_KEY and MODAL_SECRET become MODAL_PROXY_KEY and
// MODAL_PROXY_SECRET in stage 5).
var operatorSecrets = []string{
	"DOCKERHUB_TOKEN", "CLOUDFLARE_API_TOKEN", "CLOUDFLARE_ACCESS_TOKEN", "NTFY_API_TOKEN",
	"SMTP_USERNAME", "SMTP_PASSWORD", "SMTP_SENDER_EMAIL", "SMTP_HOST_NAME", "SMTP_HOST_PORT",
	"AUDIO_SIGN_SECRET", "S3_ACCESS_KEY_ID", "S3_SECRET_ACCESS_KEY", "S3_ENDPOINT_URL", "S3_REGION",
	"REGISTRY_USERNAME", "REGISTRY_PASSWORD", "RUNPOD_API_KEY", "RUNPOD_POD_KEY",
	"MODAL_PROXY_KEY", "MODAL_PROXY_SECRET", "MODAL_KEY", "MODAL_SECRET",
	"MODAL_TOKEN_ID", "MODAL_TOKEN_SECRET", "FCBH_DBP_KEY",
}

// customerSecrets may be stored per customer, as customer/NAME (section 3.2).
var customerSecrets = []string{"FCBH_DBP_KEY"}

// secretSet asks for a secret's value and stores it in the credential store.  The operating
// system's tool reads the value, so it is never echoed or seen here.
func secretSet(opt options, name string) error {
	stored := name
	if opt.customer != "" {
		if !slices.Contains(customerSecrets, name) {
			return fmt.Errorf("%s is the operator's, not a customer's; only %v are per customer", name, customerSecrets)
		}
		stored = opt.customer + "/" + name
	} else if !slices.Contains(operatorSecrets, name) {
		return fmt.Errorf("%s is not one of article's secrets: %v", name, operatorSecrets)
	}
	fmt.Println("enter the value of", stored, "(it is not shown)")
	if err := secret.Prompt(stored); err != nil {
		return errors.New("could not store " + stored + ": " + err.Error())
	}
	if secret.Get(stored) == "" {
		return errors.New(stored + " was not stored")
	}
	fmt.Println("stored", stored)
	return nil
}
