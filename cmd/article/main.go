// article (arti cle: command line executive) configures and deploys arti from the YAML files in
// the private arti_config repository.  See SPEC.md in this folder.  Stages 1 to 5 have:
//
//	article config check
//	article config push
//	article config get PATH
//	article secret set SECRET [--customer NAME]
//	article secrets push [WORKER...]
//	article workers deploy [WORKER...]
//	article access push [--customer NAME]
//	article build vX.Y.Z
//	article image set [vX.Y.Z] [--customer NAME]
//	article status [--customer NAME]
//
// Every command takes --config-dir DIR; pushes, deploys and build take --dirty.
// Flags may come before or after the command.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/artificial-polyglot/arti/cmd/article/config"
)

const usage = `usage:
  article config check                 check the files, secrets and what is deployed; changes nothing
  article config push                  write the configuration to Workers KV
  article config get PATH              print one value, such as customer.dev.runpod.endpoint
  article secret set SECRET [--customer NAME]
                                       store a secret in the credential store
  article secrets push [WORKER...]     set the Workers' secrets from the credential store
  article workers deploy [WORKER...]   generate the Workers' .toml files and deploy them
  article access push [--customer NAME]
                                       create or update each customer's Access policy and application
  article build vX.Y.Z                 build and push the image, and record its tag
  article image set [vX.Y.Z] [--customer NAME]
                                       install each customer's image on RunPod and Modal; a tag
                                       needs --customer, and is written to that customer's file
  article status [--customer NAME]     each customer's pages, images, and running jobs

--config-dir  the arti_config folder (default $ARTI_CONFIG_DIR, else arti_config beside the arti checkout)
--dirty       run even if arti_config has uncommitted changes
--customer    secret set: store a customer's secret (NAME/SECRET); only FCBH_DBP_KEY is per customer
              image set, status, access push: this customer only (default: every customer)`

type options struct {
	configDir string
	dirty     bool
	customer  string
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "article:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	var opt options
	flags := flag.NewFlagSet("article", flag.ContinueOnError)
	flags.Usage = func() { fmt.Fprintln(os.Stderr, usage) }
	flags.StringVar(&opt.configDir, "config-dir", "", "")
	flags.BoolVar(&opt.dirty, "dirty", false, "")
	flags.StringVar(&opt.customer, "customer", "", "")
	words, err := parseInterspersed(flags, args)
	if err != nil {
		return err
	}
	command := strings.Join(words[:min(2, len(words))], " ")
	switch {
	case command == "config check" && len(words) == 2:
		return configCheck(opt)
	case command == "config push" && len(words) == 2:
		return configPush(opt)
	case command == "config get" && len(words) == 3:
		return configGet(opt, words[2])
	case command == "secrets push":
		return secretsPush(opt, words[2:])
	case command == "access push" && len(words) == 2:
		return accessPush(opt)
	case command == "workers deploy":
		return workersDeploy(opt, words[2:])
	case command == "secret set" && len(words) == 3:
		return secretSet(opt, words[2])
	case len(words) == 1 && words[0] == "status":
		return status(opt)
	case command == "image set":
		return imageSet(opt, words[2:])
	case len(words) == 2 && words[0] == "build":
		return build(opt, words[1])
	}
	flags.Usage()
	return errors.New("unknown command: " + strings.Join(words, " "))
}

// parseInterspersed lets flags appear anywhere among the command words.
func parseInterspersed(flags *flag.FlagSet, args []string) ([]string, error) {
	var words []string
	for {
		if err := flags.Parse(args); err != nil {
			return nil, err
		}
		args = flags.Args()
		if len(args) == 0 {
			return words, nil
		}
		words = append(words, args[0])
		args = args[1:]
	}
}

func loadConfig(opt options) (*config.Config, error) {
	dir, err := config.FindDir(opt.configDir)
	if err != nil {
		return nil, err
	}
	return config.Load(dir)
}
