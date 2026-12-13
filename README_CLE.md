# article commands

`article` (arti command line executive) configures and deploys arti from the YAML files in the
private `arti_config` repository. The full design is in [cmd/article/SPEC.md](cmd/article/SPEC.md);
setup is in [README_SETUP.md](README_SETUP.md).

```bash
go install ./cmd/article
```

## Usage

This is what `article` prints when it is run with no command or an unknown one.

```
usage:
  article config check                 check the files, secrets and what is deployed; changes nothing
  article config push                  write the configuration to Workers KV
  article config get PATH              print one value, such as customer.dev.runpod.endpoint
  article secret set [--customer NAME] SECRET
                                       store a secret in the credential store
  article secrets push [WORKER...]     set the Workers' secrets from the credential store
  article workers deploy [WORKER...]   generate the Workers' .toml files and deploy them
  article build vX.Y.Z                 build and push the image, and record its tag
  article image set [vX.Y.Z]           install each customer's image on RunPod and Modal; a tag
                                       needs --customer, and is written to that customer's file
  article status                       each customer's pages, images, and running jobs

--config-dir  the arti_config folder (default $ARTI_CONFIG_DIR, else arti_config beside the arti checkout)
--dirty       run even if arti_config has uncommitted changes
--customer    secret set: store a customer's secret (NAME/SECRET); only FCBH_DBP_KEY is per customer
              image set, status: this customer only (default: every customer)
```

The sections below explain each command in more detail.

## Flags

Flags can go before or after the command.

| Flag | Meaning |
|---|---|
| `--config-dir DIR` | The arti_config folder. The default is `$ARTI_CONFIG_DIR`, otherwise `arti_config` beside the arti checkout. |
| `--dirty` | Run even if arti_config has uncommitted changes. Pushes, deploys and `build` refuse without it. |
| `--customer NAME` | Limits `image set` and `status` to one customer. Makes `secret set` store a customer's secret. |

## Configuration

**`article config check`**
Checks the YAML files, the secrets in the credential store, and the image tags on Docker Hub.
It changes nothing, so run it before anything else.

**`article config push`**
Writes the operator and customer records to Workers KV, where the run and view Workers read them.

**`article config get PATH`**
Prints one value from the configuration, such as `customer.dev.runpod.endpoint`.

## Secrets

**`article secret set [--customer NAME] SECRET`**
Asks for a secret's value and stores it in the operating system's credential store. The value
is never shown. With `--customer`, the secret is stored as `NAME/SECRET`; only `FCBH_DBP_KEY`
is per customer.

**`article secrets push [WORKER...]`**
Copies the secrets that each Worker needs from the credential store into Cloudflare. With no
names, it does both Workers (`run` and `view`).

## Workers

**`article workers deploy [WORKER...]`**
Generates each Worker's `.toml` file from the configuration and deploys it with wrangler. With no
names, it deploys `run` and `view`.

## Images

**`article build vX.Y.Z`**
Builds the arti Docker image with `ARTI_VERSION` set to the tag, pushes it to Docker Hub, and
records the tag as `docker.latest` in operator.yaml. It does not install the image for any
customer.

**`article image set [--customer NAME] [vX.Y.Z]`**
Installs each customer's image on its RunPod endpoint and its Modal app. Given a tag, it needs
`--customer`. It writes the tag to that customer's file, commits it, and runs `config push`. With
no tag, it reinstalls each customer's recorded image.

## Status

**`article status [--customer NAME]`**
Shows each customer's pages, the image it should run, and the image actually on RunPod and
Modal. It also shows running jobs and workers, and the last build. It warns when an endpoint
is not running the customer's image.

## Usual order for a new release

```bash
article build v0.1.166
```

```bash
article image set v0.1.166 --customer dev
```

```bash
article workers deploy run
```
