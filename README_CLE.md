# article commands

`article` (Arti command line executive) configures and deploys Arti from the YAML files in the
private `arti_config` repository. The full design is in [cmd/article/SPEC.md](cmd/article/SPEC.md);
setup is in [README_SETUP.md](README_SETUP.md).

```bash
go install ./cmd/article
```

In the commands below, words in capitals stand for a value you supply: `NAME` is a customer,
such as `dev`; `SECRET` is a secret's name; `vX.Y.Z` is an image tag, such as `v0.1.168`.

## Flags

| Flag | Meaning |
|---|---|
| `--config-dir DIR` | The arti_config folder. The default is `$ARTI_CONFIG_DIR`, otherwise `arti_config` beside the arti checkout. Every command takes it. |
| `--dirty` | Run even if arti_config has uncommitted changes. Pushes, deploys and `build` refuse without it. |
| `--customer NAME` | Limits `image set`, `access push` and `status` to one customer. Makes `secret set` store a customer's secret. |

Put flags at the end of the command, after its other words.

## Configuration

Checks the YAML files, the secrets in the credential store, the image tags on Docker Hub, and the
CORS rules on the input buckets. It also compares what is in Workers KV and the Access policies
with the configuration, and reports every difference. It cannot read back the Workers' secrets,
and does not compare the deployed Workers. It changes nothing, so run it before anything else.

```bash
article config check
```

Writes the operator and customer records to Workers KV, where the run and view Workers read them.

```bash
article config push
```

Prints one value from the configuration, such as `customer.dev.runpod.endpoint`.

```
article config get PATH
```

## Secrets

Asks for a secret's value and stores it in the operating system's credential store. The value
is never shown.

```
article secret set SECRET
```

With `--customer`, the secret is stored as `NAME/SECRET`. Only `FCBH_DBP_KEY` is per customer.

```
article secret set FCBH_DBP_KEY --customer NAME
```

Copies the secrets that each Worker needs from the credential store into Cloudflare, for both
Workers (`run` and `view`).

```bash
article secrets push
```

Or for one Worker only.

```
article secrets push WORKER
```

## Workers

Generates each Worker's `.toml` file from the configuration and deploys `run` and `view` with
wrangler. It refuses to deploy onto a hostname that no Access application protects, so for a new
hostname run `access push` first.

```bash
article workers deploy
```

Or one Worker only.

```
article workers deploy WORKER
```

## Access

Creates or updates each customer's Cloudflare Access policy and application, both named
`arti-<customer>`. The policy allows the operator's emails (operator.yaml `access.emails`) and the
customer's emails and email domains; the application covers the customer's own hostnames. The
Workers' own Access setting protects their `workers.dev` hostnames. Run it before
`workers deploy` for a new hostname. Nothing is deleted: an application that is no longer
needed, or one made by hand for the same hostnames, is reported for you to remove in the
dashboard.

```bash
article access push
```

Or one customer only.

```
article access push --customer NAME
```

## Images

Builds the Arti Docker image with `ARTI_VERSION` set to the tag, pushes it to Docker Hub, and
records the tag as `docker.latest` in operator.yaml. It does not install the image for any
customer.

```
article build vX.Y.Z
```

Installs a new tag for one customer on its RunPod endpoint and its Modal app, with the customer's
secrets. It writes the tag to that customer's file, commits it, and runs `config push` itself.

```
article image set vX.Y.Z --customer NAME
```

Reinstalls each customer's recorded image, for instance after its secrets change.

```bash
article image set
```

Or one customer's recorded image only.

```
article image set --customer NAME
```

## Status

Shows each customer's pages, the image it should run, and the image actually on RunPod and
Modal. It also shows running jobs and workers, and the last build. It warns when an endpoint
is not running the customer's image.

```bash
article status
```

Or one customer only.

```
article status --customer NAME
```

## Which command after which change

| After changing | Run |
|---|---|
| Bucket names, endpoints, or other values in the YAML files | `config push` |
| Who may sign in (the `access` lists) | `access push` |
| A new hostname | `config push`, `access push`, then `workers deploy` |
| The run or view page, or `validate.wasm` | `workers deploy WORKER` |
| A secret the Workers use | `secrets push` |
| A secret the containers use, such as `FCBH_DBP_KEY` | `image set`, with no tag, which reinstalls with the new secrets |
| The code | `build vX.Y.Z`, then `image set vX.Y.Z --customer NAME` |

Run `config check` afterwards to confirm that nothing differs from the configuration.

## Usual order for a new release

Check that the configuration and what is deployed agree.

```bash
article config check
```

Build and push the image.

```
article build vX.Y.Z
```

Install it for the dev customer and try it there.

```
article image set vX.Y.Z --customer dev
```

Deploy the run Worker if its page or validate.wasm changed.

```bash
article workers deploy run
```

Once it works on dev, move each other customer to the same tag.

```
article image set vX.Y.Z --customer NAME
```
