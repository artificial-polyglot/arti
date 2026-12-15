# Setting up arti from scratch

This guide is for someone starting from this repository with their own accounts.  Everything
that names an account, a bucket or a customer is in a small private configuration repository,
not in this code.  The `article` command (`cmd/article`, specified in `cmd/article/SPEC.md`)
reads that configuration and sets up the Workers, the GPU services and the images from it.

The words used here:

- **operator**: whoever runs the accounts (Cloudflare, RunPod, Modal, Docker Hub).
- **customer**: one set of users with their own buckets, run page, RunPod endpoint, Modal
  environment and image version.  A deployment such as dev, staging or production is a customer.

---

## 1. Tools

- **Go** (1.26 or later): builds and runs `article`.
- **Node.js and wrangler** (`npm install -g wrangler`): `article` uses wrangler for the Workers.
- **TinyGo**, and optionally **wasm-opt**: builds `validate.wasm` for the run page
  (see `web-cloudflare/validate_wasm/README.md`).
- **Modal** (`pip install modal`): `article image set` deploys the Modal app with it.
- **Docker**, only to build your own image (section 8).
- The **aws CLI** is optional; it is handy for browsing the R2 buckets.

## 2. Accounts and resources created by hand

These need high-privilege credentials or a human decision, so they are made once in each
service's console (SPEC.md 2.5):

- Cloudflare: a Workers KV namespace (`wrangler kv namespace create arti-config`), and for each
  customer three R2 buckets (input, output, models).
- One R2 API token with object read and write on every customer's buckets.
- RunPod: one account, and a serverless endpoint per customer.
- Modal: one workspace, an environment per customer (`modal environment create NAME`), and a
  proxy auth token turned on for those environments.
- An SMTP account and an ntfy.sh account, if requests use email or ntfy notifications.
- An FCBH DBP key per customer, if requests download from the Digital Bible Platform.

## 3. The configuration repository

Copy `config.example/` to a **private** repository of your own, named `arti_config` and kept
beside this checkout (or point `--config-dir` or `$ARTI_CONFIG_DIR` at it).  Never put it in this
repository, and never put secret values in it.

- `operator.yaml`: the Docker Hub repository, Cloudflare account and KV namespace, storage
  endpoint, pod and Modal settings.
- `customers/<name>.yaml`, one per customer: the image tag it runs, its hostnames, who may sign
  in, its buckets, the platforms its run page offers, its RunPod endpoint and Modal environment.

Commit changes there before running `article`; it refuses uncommitted configuration unless given
`--dirty`.

## 4. Secrets

Secret values live in the system credential store (the macOS Keychain), never in a file.  Store
each with:

```bash
go run ./cmd/article secret set NAME
```

The full list, and which outputs use each, is in SPEC.md 2.4.  Only `FCBH_DBP_KEY` is per
customer:

```bash
go run ./cmd/article secret set FCBH_DBP_KEY --customer dev
```

## 5. Check and push the configuration

```bash
go run ./cmd/article config check
```

```bash
go run ./cmd/article config push
```

`config check` changes nothing; it reports missing values, secrets and image tags.  `config push`
writes the configuration to Workers KV, where the Workers read it.

## 6. The Workers

```bash
go run ./cmd/article secrets push
```

```bash
go run ./cmd/article workers deploy
```

Build `validate.wasm` into `web-cloudflare/runner/public` first (see
`web-cloudflare/validate_wasm/README.md`).

Protect both Workers with **Cloudflare Zero Trust Access** for each customer's hostnames.  The
Workers refuse requests that have no Access identity.  See `web-cloudflare/authentication/README.md`.

## 7. Install an image for a customer

Each customer runs the tag in its own file, so dev, staging and production can run different
versions.  To move a customer to a tag, install it and record it in one step:

```bash
go run ./cmd/article image set v0.1.164 --customer dev
```

This sets the customer's RunPod secrets, endpoint image and environment, restarts idle workers,
writes and deploys the Modal app, then writes the tag to `customers/dev.yaml` and commits it in
`arti_config`.  With no tag, `image set` reinstalls each customer's recorded tag, which repairs an
endpoint whose environment was changed by hand.

```bash
go run ./cmd/article status
```

`status` shows each customer's pages, recorded image, the image the RunPod endpoint runs, and the
jobs and containers running.

Runs are started from the customer's run page.  A request names buckets only as `s3://Input/`,
`s3://Output/` or `s3://Models/`; each job is given its customer's buckets.

## 8. Building your own image

Only needed to run code you have changed.  Set `docker.repository` in `operator.yaml` to your own
Docker Hub repository, store `DOCKERHUB_TOKEN`, and if the repository is private, store
`REGISTRY_USERNAME` and `REGISTRY_PASSWORD` (a read-only access token) and add the same login to
RunPod's registry credentials.  Then:

```bash
go run ./cmd/article build v0.1.1
```

`build` refuses a tag already on Docker Hub and an image that contains secret files, and records
the tag as `docker.latest` in `operator.yaml`.  Install it on a customer with `image set` (section 7).

## 9. Running locally (optional)

The image sets these itself, except the buckets, which each job brings.  To run components or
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
