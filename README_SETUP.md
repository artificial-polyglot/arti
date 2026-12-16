# Setting up Arti from scratch

This guide is for someone starting from this repository with their own accounts. Everything
that names an account, a bucket or a customer is in a small private configuration repository,
not in this code. The `article` command reads that configuration and sets up the Workers, the
Access policies, the GPU services and the images from it. Each command is described in
[README_CLE.md](README_CLE.md), and the full design in [cmd/article/SPEC.md](cmd/article/SPEC.md).

The words used here:

- **operator**: whoever runs the accounts (Cloudflare, RunPod, Modal, Docker Hub).
- **customer**: one set of users with their own buckets, run and view pages, RunPod endpoint,
  Modal environment and image version. A deployment such as dev, staging or production is a
  customer.

---

## 1. Tools

- **Go** (1.26 or later): builds and runs `article`.
- **Node.js and wrangler** (`npm install -g wrangler`): `article` uses wrangler for the Workers.
- **Modal** (`pip install modal`): `article image set` deploys the Modal app with it.
- **TinyGo**, and optionally **wasm-opt**, only to rebuild `validate.wasm` for the run page after
  changing the validation code (see `web-cloudflare/validate_wasm/README.md`).
- **Docker**, only to build your own image (section 9).
- The **aws CLI** is optional; it is handy for browsing the R2 buckets.

Install `article` from this checkout:

```bash
go install ./cmd/article
```

## 2. Accounts and resources created by hand

These need high-privilege credentials or a human decision, so they are made once in each
service's console. `article config check` verifies that each exists (SPEC.md 2.5).

- **Cloudflare:**
  - A Workers KV namespace: `wrangler kv namespace create arti-config`.
  - For each customer, three R2 buckets: input, output and models.
  - One R2 API token with object read and write on every customer's buckets.
  - On each input bucket, a CORS rule that lets the customer's run page upload to it. Neither the
    R2 token nor the Cloudflare token may change bucket settings, so add it in the dashboard;
    `config check` tests it and prints the rule to paste.
  - Zero Trust, set up once: a team domain, and the one-time PIN login method, so that users
    sign in with a code sent to their email.
  - For customers with their own hostnames, such as `run.example.org`, the domain must be on
    Cloudflare. The dev customer can keep the `workers.dev` hostnames.
- **RunPod:** one account, and a serverless endpoint per customer.
- **Modal:** one workspace, an environment per customer (`modal environment create NAME`), and a
  proxy auth token turned on for those environments.
- An SMTP account and an ntfy.sh account, if requests use email or ntfy notifications.
- An FCBH DBP key per customer, if requests download from the Digital Bible Platform.

## 3. The configuration repository

Copy `config.example/` to a **private** repository of your own, named `arti_config` and kept
beside this checkout (or point `--config-dir` or `$ARTI_CONFIG_DIR` at it). Never put it in this
repository, and never put secret values in it.

- `operator.yaml`: the Docker Hub repository, Cloudflare account and KV namespace, storage
  endpoint, pod and Modal settings, and the operator's emails, who may sign in to every customer.
- `customers/<name>.yaml`, one per customer: the image tag it runs, its hostnames, who may sign
  in, its buckets, the platforms its run page offers, its RunPod endpoint and Modal environment.
- `templates/`: request templates, copied to the customers' Models buckets (section 7).

Commit changes there before running `article`; it refuses uncommitted configuration unless given
`--dirty`.

## 4. Secrets

Secret values live in the system credential store (the macOS Keychain), never in a file. Store
each with:

```
article secret set SECRET
```

The full list, and which outputs use each, is in SPEC.md 2.4. Only `FCBH_DBP_KEY` is per
customer:

```
article secret set FCBH_DBP_KEY --customer NAME
```

## 5. Check and push the configuration

`config check` changes nothing. It reports missing values, secrets, buckets, CORS rules and image
tags, and anything deployed that differs from the configuration.

```bash
article config check
```

`config push` writes the configuration to Workers KV, where the Workers read it.

```bash
article config push
```

## 6. Who may sign in, and the Workers

Create each customer's Access policy and application from the `access` sections of the
configuration. Run it again whenever those lists change.

```bash
article access push
```

Then copy the secrets the Workers need into Cloudflare, and generate and deploy the run and view
Workers. `workers deploy` refuses to put a Worker on a hostname that no Access application
protects, so a customer's pages are never public, even for a moment; that is why `access push`
comes first.

```bash
article secrets push
```

```bash
article workers deploy
```

The Workers refuse requests that have no Access identity. `access push` covers each customer's
own hostnames. The `workers.dev` hostnames are protected by each Worker's own Access setting,
turned on in the dashboard under the Worker's Settings, Domains & Routes.

## 7. Templates

The run page builds each request from a template in the `templates` folder of the customer's
Models bucket, so a new customer cannot run anything until it has one. Start with
`config.example/templates/QA.yaml`, which trains a model, runs speech to text and the filters,
and writes the compare report. Its settings are the result of extensive testing. Set its
`run.platform` to a platform the customer is offered, then copy it to the bucket, for example:

```
wrangler r2 object put MODELS_BUCKET/templates/QA.yaml --file QA.yaml --remote
```

Templates are described in [README_YAML.md](README_YAML.md#templates-and-the-run-page).

## 8. Install an image for a customer

Each customer runs the tag in its own file, so dev, staging and production can run different
versions. To move a customer to a tag, install it and record it in one step:

```
article image set vX.Y.Z --customer NAME
```

This sets the customer's RunPod secrets, endpoint image and environment, restarts idle workers,
writes and deploys the Modal app, then writes the tag to the customer's file and commits it in
`arti_config`. With no tag, `image set` reinstalls each customer's recorded tag, which repairs an
endpoint whose environment was changed by hand.

`status` shows each customer's pages, recorded image, the image the RunPod endpoint runs, and the
jobs and containers running.

```bash
article status
```

The customer can now sign in to its run page and start a run ([README_USER.md](README_USER.md)).

## 9. Building your own image

Only needed to run code you have changed. Set `docker.repository` in `operator.yaml` to your own
Docker Hub repository, store `DOCKERHUB_TOKEN`, and if the repository is private, store
`REGISTRY_USERNAME` and `REGISTRY_PASSWORD` (a read-only access token). Then:

```
article build vX.Y.Z
```

`build` refuses a tag already on Docker Hub and an image that contains secret files, and records
the tag as `docker.latest` in `operator.yaml`. Install it on a customer with `image set`
(section 8).

## 10. Running locally (optional)

The image sets these itself, except the buckets, which each job brings. To run components or
tests on your own machine, set them in your shell:

| Variable | Meaning |
|---|---|
| `FCBH_DATASET_DB` | Directory for the dataset databases |
| `FCBH_DATASET_FILES` | Directory for downloaded audio and text |
| `FCBH_DATASET_TMP` | Directory for temporary files and reports |
| `FCBH_DATASET_LOG_FILE`, `FCBH_DATASET_LOG_LEVEL` | Log file and level (e.g. `DEBUG`) |
| `FCBH_DATASET_IN_BUCKET`, `FCBH_DATASET_IO_BUCKET`, `FCBH_MODELS_BUCKET` | The buckets `s3://Input/`, `s3://Output/` and `s3://Models/` stand for |
| `FCBH_MMS_ADAPTER_PYTHON`, `FCBH_UROMAN_EXE` | The Python and uroman used by the MMS steps |
| `GOPROJ` | Path to this repository |
| `S3_ACCESS_KEY_ID`, `S3_SECRET_ACCESS_KEY`, `S3_ENDPOINT_URL`, `S3_REGION` | R2 access, from the environment or the credential store |

Training and inference need a GPU: CUDA, or Apple MPS with `PYTORCH_ENABLE_MPS_FALLBACK=1`.
