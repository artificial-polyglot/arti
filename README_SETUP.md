# Setting up arti from scratch

This guide is for someone starting from this repository with their own accounts.  It has two parts:

- **Part 1** sets up a working system that uses the published Docker image
  `garyngriswold/arti2`.  Start here.
- **Part 2** adds what you need to build and run your own image.  Do it once Part 1 works, and
  only if you change the code.

The Docker image holds the installation of the AI models and Python packages.  So most of the
work is creating accounts, storing secrets, and changing a few names that belong to the original
author.

---

# Part 1: Install using the published image

## 1. Tools

Install these on the machine you will work from:

- **Go** (1.26 or later): runs the dispatch programs and reads secrets.
- **Python 3**: the dispatch scripts call `python3`.  `run_request.py` needs
  `pip install requests`, and Modal needs `pip install modal`.
- **Node.js and wrangler** (`npm install -g wrangler`): deploys the Cloudflare Workers.
- **TinyGo**, and optionally **wasm-opt**: builds `validate.wasm` for the run page
  (see `web-cloudflare/validate_wasm/README.md`).
- The **aws CLI** is optional; it is handy for browsing the R2 buckets.

You don't need Docker for Part 1.

## 2. Accounts

| Account | Needed for | Required? |
|---|---|---|
| Cloudflare | R2 buckets, the `view` and `run` Workers, Zero Trust login | Yes |
| RunPod and/or Modal | GPU runs | At least one |
| ntfy.sh | Phone notifications | Optional |
| An SMTP mail server | Email notifications | Optional |
| FCBH Digital Bible Platform | Downloading audio and text from DBP | Only for DBP input |

## 3. Cloudflare R2 buckets

Create these buckets in your Cloudflare account:

- `arti-input`: uploaded audio and text.
- `arti-output`: results and reports.
- `arti-models`: trained adapters and other models.

R2 bucket names only need to be unique within one Cloudflare account.  So you can use these same
names, and you must if you use the published image, because it has them built in.

Then create an **R2 API token** with read and write access to these buckets.  It gives you the
values for `S3_ACCESS_KEY_ID`, `S3_SECRET_ACCESS_KEY` and `S3_ENDPOINT_URL`
(`https://<account-id>.r2.cloudflarestorage.com`).  Set `S3_REGION` to `auto`.

## 4. Secrets

arti reads each secret from the environment first, then from the system credential store
(`utility/secret`).  To store one:

- **macOS:** `security add-generic-password -a "$USER" -s NAME -w` (asks for the value)
- **Windows:** `cmdkey /generic:NAME /user:arti /pass` (asks for the value)
- **Linux and others:** environment variables only

| Secret | Purpose | Required? |
|---|---|---|
| `S3_ACCESS_KEY_ID`, `S3_SECRET_ACCESS_KEY`, `S3_ENDPOINT_URL`, `S3_REGION` | R2 access | Yes |
| `RUNPOD_API_KEY` | Submitting RunPod jobs and setting the endpoint image | For RunPod |
| `MODAL_TOKEN_ID`, `MODAL_TOKEN_SECRET` | `run_modal.sh` and `modal_deploy.sh` | For Modal |
| `NTFY_API_TOKEN` | ntfy notifications | Optional |
| `SMTP_SENDER_EMAIL`, `SMTP_HOST_NAME`, `SMTP_HOST_PORT`, `SMTP_PASSWORD` | Email notifications | Optional |
| `FCBH_DBP_KEY` | DBP downloads | Only for DBP input |
| `CLOUDFLARE_API_TOKEN` | Cloudflare API access from scripts | Optional |

ntfy and SMTP are needed only if a request uses them in its `NotifyOk` or `NotifyErr` blocks.

To check that a secret can be found, without printing it:

```bash
go run ./utility/secret/arti_secret S3_REGION >/dev/null && echo found
```

## 5. Change these values

These names belong to the original author's accounts and are written into the code.  Replace
each one with your own.

| Value | What it is | Where |
|---|---|---|
| `gb0sb7j7fauouy` | RunPod serverless endpoint id | `cmd/dispatch/runpod/runpod.go` (`DefaultEndpoint`), `cmd/dispatch/runpod/run_request.py`, `cmd/dispatch/runpod/runpod_set_image.sh` (or set `RUNPOD_ENDPOINT`), `web-cloudflare/runner/runner.js` (`RUNPOD_ENDPOINT`) |
| `https://ntfy.sh/arti2` | ntfy topic | `cmd/dispatch/runpod/runpod.go`, `cmd/dispatch/runpod/run_request.py` |
| `WORKSPACE` in `MODAL_SUBMIT_URL` | Your Modal workspace name | `web-cloudflare/runner/runner.js` |
| `arti2` in `*.arti2.workers.dev` | Your Cloudflare workers.dev subdomain | Comments in `web-cloudflare/*/`, and `web-cloudflare/runner/public/runner_client.js` (header line of a saved request) |

You must change the ntfy topic even if you never use ntfy yourself.  Topics on ntfy.sh are
global, so the original topic belongs to someone else.

Keep `garyngriswold/arti2` as it is for now.  Part 2 changes it.

## 6. Choose an image version

Pick a tag of `garyngriswold/arti2` from Docker Hub, normally the newest, for example `v0.1.154`.
The steps below use `vX.Y.Z` for it.

## 7. GPU service

### RunPod

1. Create a **serverless endpoint** that uses the image `garyngriswold/arti2:vX.Y.Z`.
2. In the endpoint's environment variables, set the S3 variables and any optional ntfy, SMTP and
   DBP secrets.  The container reads secrets only from its environment.
3. Put the endpoint id into the places listed in section 5.
4. To move to a newer version later, run the script below.  It also restarts idle workers, so that
   no job runs on the old image:

   ```bash
   cmd/dispatch/runpod/runpod_set_image.sh vX.Y.Z
   ```

Runs can then be started with `cmd/dispatch/runpod/run_request.py` or from the run page.  See
`cmd/dispatch/runpod/README.md`.

### Modal

1. Create a Modal secret named **`arti`** that holds the same variables as the RunPod endpoint:
   `S3_*`, plus `NTFY_API_TOKEN`, `SMTP_*` and `FCBH_DBP_KEY` if used.
2. Deploy the app for the run page.  Deploy again to move to a newer version:

   ```bash
   cmd/dispatch/modal/modal_deploy.sh vX.Y.Z
   ```

3. Create a **Modal proxy auth token**, and turn it on for the environment the app is deployed in
   (normally `main`); until then Modal rejects it as invalid credentials.  Its key and secret
   become the run Worker's `MODAL_KEY` and `MODAL_SECRET` (section 8).

Runs can also be started from the command line with `cmd/dispatch/modal/run_modal.sh`.  See
`cmd/dispatch/modal/README.md`.

## 8. Cloudflare Workers

Run `wrangler login` once.  Each Worker uses the bucket names from section 3.

### view (reports and results): `web-cloudflare/viewer`

```bash
cd web-cloudflare/viewer
wrangler secret put AUDIO_SIGN_SECRET -c viewer.toml   # any long random string
wrangler deploy -c viewer.toml
```

### run (the run form): `web-cloudflare/runner`

First build `validate.wasm` into `runner/public` (see `web-cloudflare/validate_wasm/README.md`).
Then:

```bash
cd web-cloudflare/runner
wrangler secret put RUNPOD_API_KEY -c runner.toml
wrangler secret put MODAL_KEY -c runner.toml
wrangler secret put MODAL_SECRET -c runner.toml
wrangler deploy -c runner.toml
```

You only need to set the secrets for the services you use.

`web-cloudflare/upload` is a template and is not part of the setup.

### Zero Trust login (required)

Protect both Workers with **Cloudflare Zero Trust Access**.  In each Worker's Settings, under
Domains & Routes, turn on Cloudflare Access, then allow users by email address.  The run Worker
refuses `/api/*` requests that have no Access identity.  Without Access, anyone with the URL
could start runs or read results.  See `web-cloudflare/authentication/README.md`.

## 9. Part 1 checklist

- [ ] Tools installed (section 1)
- [ ] The three R2 buckets and an R2 API token (section 3)
- [ ] Secrets stored (section 4)
- [ ] The values in section 5 changed to your own
- [ ] RunPod endpoint and/or Modal app on `garyngriswold/arti2:vX.Y.Z`, with the secrets (section 7)
- [ ] `view` and `run` Workers deployed, with their secrets (section 8)
- [ ] Zero Trust Access on both Workers (section 8)
- [ ] A test run started from the run page, and its report opened in `view`

---

# Part 2: Building your own image

You only need this to run code that you have changed.  It adds to Part 1; nothing in Part 1 is
undone.

## 10. More tools and accounts

- **Docker**, which can build `linux/amd64` images.  On Apple silicon, Docker Desktop does this
  through emulation, so a build is slow.
- A **Docker Hub** account and a repository, for example `yourname/arti2`.  A public repository
  is simplest; a private one needs the extra Modal step in section 13.
- Optionally, store a Docker Hub access token as the secret `DOCKERHUB_TOKEN`.

## 11. Change these values too

| Value | What it is | Where |
|---|---|---|
| `garyngriswold/arti2` | Docker Hub repository | `Docker/build_image.sh`, `cmd/dispatch/runpod/runpod_set_image.sh`, `cmd/dispatch/modal/modal_deploy.sh`, `cmd/dispatch/modal/run_modal.sh` (examples), `cmd/dispatch/modal/arti_modal.py` (doc) |
| `https://ntfy.sh/arti2` | ntfy topic for build messages | `Docker/build_image.sh` |

If you change the bucket names, also change the `FCBH_*_BUCKET` lines in `Docker/Dockerfile` and
the `bucket_name` lines in `web-cloudflare/*/*.toml`.  Keeping the names is easier.

## 12. Build and push

Choose your own version numbers.  For example, starting at `v0.1.1`:

```bash
docker login
Docker/build_image.sh v0.1.1
```

`build_image.sh` refuses to push an image that contains secret files.

## 13. Point the GPU service at your image

**RunPod:**

```bash
cmd/dispatch/runpod/runpod_set_image.sh v0.1.1
```

**Modal:**

```bash
cmd/dispatch/modal/modal_deploy.sh v0.1.1
```

If your repository is private, first create a Modal secret named `dockerhub`, holding
`REGISTRY_USERNAME` and `REGISTRY_PASSWORD` (a read-only access token).  Then set
`ARTI_REGISTRY_SECRET=dockerhub` before you deploy.  RunPod also needs registry credentials for a
private image; add them in the endpoint's settings.

Repeat sections 12 and 13 for each new build.

## 14. Running locally (optional)

The image sets these itself.  To run components or tests on your own machine, set them in your
shell:

| Variable | Meaning |
|---|---|
| `FCBH_DATASET_DB` | Directory for the dataset databases |
| `FCBH_DATASET_FILES` | Directory for downloaded audio and text |
| `FCBH_DATASET_TMP` | Directory for temporary files and reports |
| `FCBH_DATASET_LOG_FILE`, `FCBH_DATASET_LOG_LEVEL` | Log file and level (e.g. `DEBUG`) |
| `FCBH_DATASET_IN_BUCKET`, `FCBH_DATASET_IO_BUCKET`, `FCBH_MODELS_BUCKET` | `arti-input`, `arti-output`, `arti-models` |
| `FCBH_MMS_ADAPTER_PYTHON`, `FCBH_UROMAN_EXE` | The Python and uroman used by the MMS steps |
| `GOPROJ` | Path to this repository |

Training and inference need a GPU: CUDA, or Apple MPS with `PYTORCH_ENABLE_MPS_FALLBACK=1`.
