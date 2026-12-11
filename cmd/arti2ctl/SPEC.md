# arti2ctl: configuration, deployment and customers

Status: draft for review (third version: written as inputs, process and outputs).  Nothing here
is built yet.

Today the names of the original author's accounts are written into the code: the RunPod endpoint
id, the ntfy topic, the Modal URL, the Cloudflare subdomain and the bucket names.  Each deployment
step is a separate script.  This spec moves every setting into YAML files, kept in git, and
replaces the scripts with one tool, `arti2ctl`.

The spec has three parts:

- **Inputs** (section 2): every field of the configuration files, every secret, and the resources
  the operator creates by hand.
- **Process** (section 3): what `arti2ctl` and the Workers do beyond copying a value from an input
  to an output: validation, lookups, generated files, checks at submission, and synchronization.
- **Outputs** (section 4): every place an input value ends up, such as a KV key, a Worker's
  `.toml`, a RunPod endpoint's environment or a job's input.

Each input field names the outputs it goes to (O1 to O9), and each output names the input fields
it comes from, so the two sections can be checked against each other.

Design choices carried over from the second version:

- **Several customers.**  One organization may run arti as a service, where each customer has
  their own buckets, GPU accounts and notifications, and can't reach another customer's data.
- **A possible move to AWS.**  The Workers might become Lambda functions, with S3 for storage.
  The configuration is plain YAML, and what is Cloudflare-specific is kept in four small modules
  (section 5).
- **Configuration is read at run time from Workers KV.**  The Workers reach R2 through its S3 API,
  with bucket names from KV, so a Worker's `.toml` holds no bucket names (O2).

Out of scope: submitting jobs from the command line (users submit only through the run page);
self-service sign-up, a customer admin site and billing; creating buckets, accounts and DNS
automatically (the operator creates them, and `config check` verifies them); and the AWS version
itself.

## 1. Terms

- **Operator**: the organization that runs arti.  It owns the Docker Hub repository, the
  Cloudflare account and the build.  Today that is the original author.
- **Customer**: one organization whose users run arti.  With one installation there is one
  customer, called `dev`.
- **Image**: one Docker image, the same for every customer.  It never contains customer values.
- **Credential store**: the operator's secret store, read by `utility/secret`: the macOS Keychain
  or Windows Credential Manager, with the environment taking precedence.
- **Binding**: a Worker's handle on a Cloudflare resource (`env.ARTI_CONFIG`), fixed in its
  `.toml` when it is deployed.

## 2. Inputs

### 2.1 Files

```
config/                       (this repository: the operator file and the dev customer)
  operator.yaml
  customers/
    dev.yaml
```

Real customers' files are client information, and they may list users' email addresses.  They
go in a private operations folder, given by `--config-dir` or `ARTI_CONFIG_DIR`, with the same
layout.

### 2.2 operator.yaml

```yaml
docker:
  repository: garyngriswold/arti2
  image: v0.1.160                      # the tag "image set" installs unless given one
cloudflare:
  account_id: 0123abcd...
  kv_namespace_id: 89ab...             # the arti-config namespace
  secrets_store_id: cdef...            # the account's Secrets Store
storage:
  endpoint: https://0123abcd....r2.cloudflarestorage.com   # S3 API endpoint; on AWS, empty
  region: auto                                             # on AWS, e.g. us-west-2
job:
  app_name: /app/arti2                 # the program the container runs
  timeout_minutes: 1000                # handler.py stops a run after this long
pod:                                   # RunPod pods, the run page's "pod" choice
  gpu: NVIDIA RTX PRO 6000 Blackwell Server Edition
  min_cuda: "12.8"                     # the image's torch is the cu128 build
  disk_gb: 128
modal:
  gpu: RTX-PRO-6000
  registry_secret: ""                  # a Modal secret with the Docker Hub login; empty while the repository is public
ntfy:
  build_topic: arti2-builds            # build messages only
```

| Field | Meaning | Outputs |
|---|---|---|
| `docker.repository` | Docker Hub repository of the image | O4 image, O5 `ARTI_IMAGE`, used by `build` |
| `docker.image` | Image tag to install; `build` writes it | O4 image, O5 `ARTI_IMAGE` |
| `cloudflare.account_id` | Cloudflare account | O2 `account_id`; used by every Cloudflare API call |
| `cloudflare.kv_namespace_id` | The `arti-config` namespace | O2 KV binding; `config push` writes to it |
| `cloudflare.secrets_store_id` | The Secrets Store | O2 secret bindings; `secrets push` writes to it |
| `storage.endpoint` | S3 API endpoint of R2 (or S3) | O1 `operator`; O4 and O5 `S3_ENDPOINT_URL` |
| `storage.region` | S3 region | O1 `operator`; O4 and O5 `S3_REGION` |
| `job.app_name` | Program the container runs | O1 `operator`; O6 `appName`, `ARTI_APP_NAME` |
| `job.timeout_minutes` | Run time limit | O1 `operator`; O6 `timeout_minutes`, `ARTI_TIMEOUT_MINUTES` |
| `pod.gpu`, `pod.min_cuda`, `pod.disk_gb` | The pod the run page creates | O1 `operator`; O6 pod request |
| `modal.gpu` | Modal GPU type | O5 `ARTI_MODAL_GPU` |
| `modal.registry_secret` | Modal secret with the Docker Hub login | O5 `ARTI_REGISTRY_SECRET` |
| `ntfy.build_topic` | Topic for build messages | used by `build` only |

### 2.3 customers/\<customer\>.yaml

```yaml
customer: dev                          # must match the file name
hostnames: [run.arti2.workers.dev, view.arti2.workers.dev]
access:                                # who may sign in; any one rule admits a person
  emails: [reviewer1@example.org]
  email_domains: []                    # e.g. [example.org]: anyone with an address there
  idp_groups: []                       # groups in the customer's own identity provider
buckets:
  input:  arti-input
  output: arti-output
  models: arti-models
platforms: [runpod, pod, modal]        # what the run page offers
runpod:
  endpoint: gb0sb7j7fauouy
modal:
  workspace: WORKSPACE
  submit_url: https://WORKSPACE--arti-submit.modal.run
notify:
  smtp: true                           # whether jobs get SMTP credentials
  ntfy_topics: [arti2]                 # the reserved topics this customer's requests may use
```

| Field | Meaning | Outputs |
|---|---|---|
| `customer` | The customer's name, and the prefix of their secrets | O1 key names; O3 secret names; O7 group name |
| `hostnames` | The run and view pages' hostnames | O1 `host:` keys; O2 routes; O7 application domains |
| `access.emails`, `access.email_domains`, `access.idp_groups` | Who may sign in | O7 group rules |
| `buckets.input`, `.output`, `.models` | The customer's three buckets | O1 `customer:`; O6 `settings` |
| `platforms` | `runpod` (serverless), `pod`, `modal` | O1 `customer:`; O9 the page's choices |
| `runpod.endpoint` | Serverless endpoint id; pods copy its image and environment | O1 `customer:`; O9 log link; `image set` |
| `modal.workspace` | Modal workspace | O9 log link; `image set` |
| `modal.submit_url` | The deployed app's submit URL | O1 `customer:` |
| `notify.smtp` | Whether jobs get SMTP credentials | O4, O5 (the `SMTP_*` variables are left out when false) |
| `notify.ntfy_topics` | ntfy topics the customer's requests may name | O1 `customer:` |

Notification **recipients** are not configuration: they come from each request's `notify_ok` and
`notify_err` lists, which the customer's run-page templates provide.

### 2.4 Secrets

Secrets are inputs too, but only their names are in the files.  Their values are in the
credential store, set with `arti2ctl secret set`.  A customer's secrets are named with the
customer as a prefix (`acme/RUNPOD_API_KEY`).

| Secret | Owner | Outputs |
|---|---|---|
| `DOCKERHUB_TOKEN` | operator | used by `build` only |
| `CLOUDFLARE_API_TOKEN` | operator | used by `config push`, `secrets push`, `access push`, `workers deploy` |
| `NTFY_API_TOKEN` | operator | used by `build` only (build messages) |
| `AUDIO_SIGN_SECRET` | operator | O3 (the view Worker's signed links) |
| `REGISTRY_USERNAME`, `REGISTRY_PASSWORD` | operator | O5 `dockerhub` secret, once the repository is private |
| `<c>/S3_ACCESS_KEY_ID`, `<c>/S3_SECRET_ACCESS_KEY` | customer | O3, O4, O5 |
| `<c>/RUNPOD_API_KEY` | customer | O3 (the run Worker submits serverless jobs) |
| `<c>/RUNPOD_POD_KEY` | customer | O3 (the run Worker creates pods) |
| `<c>/MODAL_PROXY_KEY`, `<c>/MODAL_PROXY_SECRET` | customer | O3 (the run Worker submits to Modal) |
| `<c>/MODAL_TOKEN_ID`, `<c>/MODAL_TOKEN_SECRET` | customer | used by `image set` to deploy to Modal |
| `<c>/NTFY_API_TOKEN`, `<c>/FCBH_DBP_KEY` | customer | O4, O5 |
| `<c>/SMTP_PASSWORD`, `<c>/SMTP_SENDER_EMAIL`, `<c>/SMTP_HOST_NAME`, `<c>/SMTP_HOST_PORT` | customer | O4, O5, when `notify.smtp` is true |

### 2.5 Resources created by hand

These need high-privilege credentials or a human decision, so the operator creates them once.
`config check` verifies that each exists.

- The `arti-config` KV namespace and the Secrets Store.
- Per customer: the three buckets, and an R2 API token with object read and write on those
  buckets only (`<c>/S3_*`).
- Per customer: a RunPod account with a serverless endpoint, and a Modal workspace.
- Per customer: hostnames on a domain the operator owns, with DNS and certificates (open
  question 2).  The `dev` customer may keep its workers.dev hostnames.
- Per customer: reserved ntfy topics, and an SMTP account.

## 3. Process

Most values are copied unchanged from an input to an output.  This section covers everything
else.

### 3.1 Validation (`config check`, and the start of every push)

- Files are read with strict YAML decoding (`KnownFields(true)`, as request files are), so a
  misspelt field is an error.
- `customer` matches the file name.
- No hostname, bucket or ntfy topic appears in two customers' files.
- Every name in `platforms` has its section: `runpod` and `pod` need `runpod.endpoint`; `modal`
  needs `modal.workspace` and `modal.submit_url`.
- Every secret the files call for exists in the credential store, checked without printing it.
- The resources in section 2.5 exist, and the image tag is on Docker Hub.
- **Drift**: each output (O1 to O7) is compared with what the files would produce, and every
  difference is reported.  `config check` changes nothing.

### 3.2 Secret names

A secret named `NAME` for customer `c` is looked up as `c/NAME`.  For `dev` only, the lookup
falls back to the unprefixed `NAME`, so today's Keychain entries keep working.  `arti2ctl`
never prints a secret value.

### 3.3 Customer lookup by hostname

A Worker serving a request finds its customer from the request's hostname: KV `host:<hostname>`
gives the customer's name, and `customer:<name>` gives the record.  Records are cached in the
Worker for one minute, so a push takes effect within a minute without a redeploy.

`config push` writes one `host:` key per entry in `hostnames`.  With one customer, both Workers'
workers.dev hostnames map to `dev`.

### 3.4 Generating the Workers' .toml files (`workers deploy`)

`runner.toml` and `viewer.toml` are generated, then deployed with `wrangler deploy`.  They are
not edited by hand; each starts with a "generated by arti2ctl" line.

- **Routes**: one custom-domain route per hostname, gathered from every customer's file (the run
  page's hostnames for `runner.toml`, the view page's for `viewer.toml`).  `workers_dev` and
  `preview_urls` are false, so every address goes through a customer's Access application.  The
  exception is `dev` while it still uses workers.dev hostnames.
- **Secrets**: wrangler binds Secrets Store secrets one at a time, so the file has one binding
  for each secret the Worker uses, for every customer.  Adding a customer therefore means
  regenerating and redeploying the Workers, as well as `config push`.

### 3.5 Access synchronization (`access push`)

For each customer, `arti2ctl` creates or updates, through Cloudflare's API:

- an **Access group**, `<customer>-users`, whose rules are the customer's `access` emails, email
  domains and identity-provider groups;
- one **Access application** covering the customer's `hostnames`, whose only policy allows that
  group.

The operator is added to every group.  A person in two customers' groups can reach both.
Adding a user is then "edit the file, `access push`", with no redeploy.  The Cloudflare token
needs "Access: Apps and Policies, edit".

### 3.6 Installing an image (`image set`)

- Checks that the tag is on Docker Hub.
- **RunPod**: sets the customer's endpoint's image and environment (O4).  Workers already
  started keep their old image, so `image set` sets the endpoint's maximum and minimum workers to
  0, waits until RunPod reports none, and restores them, as `runpod_set_image.sh` does.  If a job
  is running, it leaves the workers alone and says so.
- **Modal**: updates the customer's `arti` secret, then deploys the app with the image tag (O5).
  The first deploy prints the submit URL, which the operator puts in `modal.submit_url`.

### 3.7 Building (`build vX.Y.Z`)

Builds and pushes the image, as `Docker/build_image.sh` does, posts a message to
`ntfy.build_topic`, and writes the tag to `docker.image` in `operator.yaml`.

### 3.8 Checks when a run is submitted (run Worker)

Before submitting, the run Worker:

- refuses a platform not in the customer's `platforms`;
- refuses a request whose `s3://` paths (`database`, `audio_data`, `text_data` and any other)
  are not in one of the customer's buckets;
- refuses a request whose `notify_ok` or `notify_err` names an ntfy topic not in
  `notify.ntfy_topics`;
- sets the job's bucket names from the customer record (O6), ignoring any in the request.

These checks give a clear message before a run starts.  They are not the only protection: a path
that got past them would still be refused by R2, because the job has only that customer's R2 key.

### 3.9 Bucket names in the container

`Docker/handler.py`, and the `run` function in `arti_modal.py`, set `FCBH_DATASET_IN_BUCKET`,
`FCBH_DATASET_IO_BUCKET` and `FCBH_MODELS_BUCKET` from the job's `settings` before starting the
program.  They accept only those three names; any other key is an error, so a job's input can't
change anything else about the container.  The Dockerfile no longer sets them, so a job without
settings fails at once instead of writing to a default bucket.

Secrets never travel in a job's input, because RunPod keeps each job's input and shows it in its
console and API.

### 3.10 Pods

For the `pod` platform, the run Worker reads the customer's serverless endpoint and creates a pod
with the endpoint's image, registry and environment, plus the job's own variables (O6).  So a
pod runs the same image, with the same secrets, as the customer's serverless jobs.  A pod has no
job input, so the bucket names go in its environment directly.  When the run ends, `handler.py`
terminates the pod with `RUNPOD_API_KEY`, the pod-scoped key RunPod sets in every pod.

### 3.11 Storage from the Workers

The Workers reach R2 through its S3 API, signing requests (SigV4) with the customer's
`<c>/S3_*` key from Secrets Store, at `storage.endpoint`.  Listing returns XML, which is parsed
into the shape the R2 binding returned.  Audio streams through the Worker with the browser's
`Range` header, so seeking still works.  Signed links (`sig`, `exp`) are checked by the view
Worker as now.

## 4. Outputs

### O1. Workers KV, namespace `arti-config`

Written by `config push`; read by every Worker at run time (section 3.3).

| Key | Value | From |
|---|---|---|
| `operator` | `storage`, `job` and `pod` sections | operator.yaml |
| `customer:<c>` | `buckets`, `platforms`, `runpod.endpoint`, `modal.submit_url`, `modal.workspace`, `notify.ntfy_topics` | customers/\<c\>.yaml |
| `host:<hostname>` | the customer's name | `hostnames` |

### O2. The Workers' .toml files

Generated by `workers deploy` (section 3.4).

| File | Contents | From |
|---|---|---|
| `runner.toml` | name `run`, `account_id`, assets, one KV binding `ARTI_CONFIG`, routes, one Secrets Store binding per customer for `S3_ACCESS_KEY_ID`, `S3_SECRET_ACCESS_KEY`, `RUNPOD_API_KEY`, `RUNPOD_POD_KEY`, `MODAL_PROXY_KEY`, `MODAL_PROXY_SECRET` | `cloudflare.*`, `hostnames`, secret names |
| `viewer.toml` | name `view`, `account_id`, one KV binding `ARTI_CONFIG`, routes, Secrets Store bindings for `AUDIO_SIGN_SECRET` and each customer's `S3_*` | `cloudflare.*`, `hostnames`, secret names |

Neither file has R2 bindings or bucket names.

### O3. Cloudflare Secrets Store

Written by `secrets push`, from the credential store.  Names keep the `<c>/` prefix.

| Secret | Read by |
|---|---|
| `<c>/S3_ACCESS_KEY_ID`, `<c>/S3_SECRET_ACCESS_KEY` | both Workers, for that customer's buckets |
| `<c>/RUNPOD_API_KEY`, `<c>/RUNPOD_POD_KEY` | the run Worker |
| `<c>/MODAL_PROXY_KEY`, `<c>/MODAL_PROXY_SECRET` | the run Worker |
| `AUDIO_SIGN_SECRET` | the view Worker |

### O4. RunPod, the customer's account

Written by `image set` (open question 4).

| Where | Value | From |
|---|---|---|
| Endpoint image | `<repository>:<image>` | `docker.repository`, `docker.image` |
| Endpoint environment | `S3_ACCESS_KEY_ID`, `S3_SECRET_ACCESS_KEY` | `<c>/S3_*` |
| | `S3_ENDPOINT_URL`, `S3_REGION` | `storage.endpoint`, `storage.region` |
| | `NTFY_API_TOKEN`, `FCBH_DBP_KEY` | `<c>/` secrets |
| | `SMTP_PASSWORD`, `SMTP_SENDER_EMAIL`, `SMTP_HOST_NAME`, `SMTP_HOST_PORT` | `<c>/SMTP_*`, when `notify.smtp` |

### O5. Modal, the customer's workspace

Written by `image set`.

| Where | Value | From |
|---|---|---|
| Secret `arti` | the same variables as O4's endpoint environment | as O4 |
| Secret `dockerhub` | `REGISTRY_USERNAME`, `REGISTRY_PASSWORD` | operator secrets, once the repository is private |
| App `arti`, at deploy | `ARTI_IMAGE` | `docker.repository`, `docker.image` |
| | `ARTI_MODAL_GPU` | `modal.gpu` |
| | `ARTI_REGISTRY_SECRET` | `modal.registry_secret` |

### O6. Each job

Built by the run Worker for each run, from KV.

| Platform | Value | From |
|---|---|---|
| RunPod serverless and Modal: the job input | `request_yaml` | the user's request |
| | `appName`, `timeout_minutes` | `job.app_name`, `job.timeout_minutes` |
| | `settings.FCBH_DATASET_IN_BUCKET`, `settings.FCBH_DATASET_IO_BUCKET`, `settings.FCBH_MODELS_BUCKET` | `buckets.input`, `.output`, `.models` |
| Pod: the pod request | `gpu`, `minCudaVersion`, `disk` | `pod.gpu`, `pod.min_cuda`, `pod.disk_gb` |
| | `env`: the endpoint's environment, plus `ARTI_REQUEST_YAML`, `ARTI_APP_NAME`, `ARTI_TIMEOUT_MINUTES`, and the three bucket variables | O4, `job.*`, `buckets.*` |

### O7. Cloudflare Access

Written by `access push` (section 3.5).

| Object | Contents | From |
|---|---|---|
| Group `<c>-users` | include rules: emails, email domains, identity-provider groups, and the operator | `access.*` |
| Application `<c>` | domains: the customer's hostnames; policy: allow `<c>-users` | `hostnames` |

### O8. The image and the Dockerfile

| Where | Value | From |
|---|---|---|
| Docker Hub | `<repository>:<tag>` | `build vX.Y.Z` |
| `operator.yaml` | `docker.image` | `build` writes it back |
| `Docker/Dockerfile` | no bucket names: the three `FCBH_*_BUCKET` lines are removed | (section 3.9) |

### O9. The run page

Served by the run Worker's `/api/me`, from KV.

| Value | From |
|---|---|
| The platforms offered | `platforms` |
| RunPod log link | `runpod.endpoint` |
| Modal log link | `modal.workspace` |

### Values removed from the code

Once the outputs above are in place, these literals are deleted:

| File | Literal | Replaced by |
|---|---|---|
| `web-cloudflare/runner/runner.js` | `RUNPOD_ENDPOINT`, `MODAL_SUBMIT_URL`, `RUNPOD_LOG_URL`, `MODAL_LOG_URL`, `POD_GPU`, `POD_MIN_CUDA`, `POD_DISK_GB`, `APP_NAME`, `TIMEOUT_MINUTES` | O1 |
| `web-cloudflare/viewer/viewer.js` | `BUCKET_NAMES` | O1 |
| `web-cloudflare/*/*.toml` | R2 bindings and bucket names | O2 |
| `Docker/Dockerfile` | `FCBH_DATASET_IN_BUCKET`, `FCBH_DATASET_IO_BUCKET`, `FCBH_MODELS_BUCKET` | O6 |
| `cmd/dispatch/runpod/runpod_set_image.sh`, `cmd/dispatch/modal/modal_deploy.sh`, `Docker/build_image.sh` | endpoint id, repository name | `image set`, `build` (the scripts are deleted) |
| `cmd/dispatch/runpod/runpod.go`, `run_request.py` | `https://ntfy.sh/arti2` | retired with command-line submission |

## 5. Moving to AWS

The design keeps this possible without promising it.  The inputs don't change; the process and
outputs change as follows.

| Piece | Cloudflare | AWS |
|---|---|---|
| Page logic | Workers | Lambda functions (Node), unchanged apart from the entry point |
| Entry point | `export default { fetch }` | An adapter turning a function-URL or API Gateway event into a `Request`, and the `Response` back |
| O1, read by `config.js` | Workers KV | SSM Parameter Store, or DynamoDB |
| O3, read by `secrets.js` | Secrets Store | AWS Secrets Manager |
| `storage.js` | R2 through the S3 API | S3 through the same API: change `storage.endpoint` and `storage.region` |
| O7, read by `identity.js` | Cloudflare Access header | The identity header from an ALB with OIDC, or Cognito |
| O2 | wrangler `.toml` | Lambda configuration (a SAM or Terraform file, generated the same way) |
| Static pages | Workers assets | S3 and CloudFront |
| O4, O5 | RunPod, Modal | Unchanged; or AWS Batch job definitions if the GPUs move too |

The four modules (`config.js`, `secrets.js`, `storage.js`, `identity.js`) live in
`web-cloudflare/shared/`, and every Worker imports them.  Everything else in arti already works
with S3; `utility/s3_datastore` needs only to fall back to the default AWS credential chain (an
IAM role) when no S3 key is set.

## 6. Customer isolation

One customer must never see or change another customer's data, even through a bug in arti.  So
the separation rests on credentials and rules that the providers enforce.  The checks in section
3.8 are a second layer.

| Layer | What separates customers | Enforced by | Output |
|---|---|---|---|
| People | Each customer's hostnames have their own Access application | Cloudflare Access | O7 |
| Storage | Each customer's R2 key reaches only their buckets | R2 | O3, O4, O5 |
| Jobs | Each customer has their own RunPod account and Modal workspace, with their own secrets | RunPod, Modal | O4, O5 |
| Notifications | Each customer's ntfy topics are reserved, readable only with their token | ntfy.sh | 2.5 |
| Models | Each customer's trained models and templates are in their own models bucket | R2 | `buckets.models` |

All five are requirements for a second customer.  With only `dev`, none is needed yet, except that
the `arti2` ntfy topic should be reserved now: today anyone who guesses its name can read every
job's message and log.

Isolation is between customers, not from the operator, who administers every account.

Serverless workers keep `/workspace` (cached models and data) between jobs.  Because an endpoint
serves one customer, those files are only ever that customer's.  Pods are deleted after each job.

A second customer doesn't need a second Cloudflare account.  One is needed only if a customer
must run their own Access policies or pay Cloudflare directly.  Zero Trust plans count users
across the whole organization (the free plan allows 50).

## 7. arti2ctl commands

`arti2ctl` is a Go program in `cmd/arti2ctl`.  It runs `docker`, `wrangler` and `modal`, and
calls the Cloudflare and RunPod APIs directly.  Commands that act on customers take
`--customer NAME` (repeatable) or `--all`; with one customer, `dev` is the default.

| Command | Process | Writes |
|---|---|---|
| `config check` | 3.1 | nothing |
| `config push` | 3.1, 3.3 | O1 |
| `config get PATH` | prints one non-secret value (`customer.dev.runpod.endpoint`), for scripts | nothing |
| `secret set [--customer c] NAME` | prompts without echoing, stores in the credential store | 2.4 |
| `secrets push` | 3.2 | O3 |
| `access push` | 3.5 | O7 |
| `workers deploy` | 3.4; rebuilds `validate.wasm` if its source changed | O2, deployed |
| `build vX.Y.Z` | 3.7 | O8 |
| `image set [vX.Y.Z]` | 3.6 | O4, O5 |
| `status` | for each customer: the image on each platform, running jobs, page URLs | nothing |

The routine flow is: edit the YAML, `config check` to see what would change, then the push that
applies it.  Adding a user needs only `access push`; adding a customer needs `config push`,
`secrets push`, `access push`, `workers deploy` and `image set`.

## 8. Phases

Each phase is usable on its own.  An old script stays until the command replacing it has run
successfully once.

**Phase 1: one installation, configuration in one place.**  The `dev` files; `config check`,
`config push` and `config get`; the KV namespace; `web-cloudflare/shared/` and the Workers moved
to KV and the S3 API (3.11); `settings` in the job input (3.9).  Test that reports, audio
playback, uploads and every platform's submission work as before.  After phase 1, someone
installing arti from GitHub edits two YAML files and runs `config push`.

**Phase 2: one tool.**  `secret set`, `secrets push`, `workers deploy`, `build`, `image set`,
`status`; then delete the three scripts and the retired command-line submission.

**Phase 3: several customers.**  Customer-prefixed secrets, customer hostnames, `access push`,
and the isolation requirements of section 6.  Then add a second customer, `test2`, and check
that:

- a `test2` user is refused at `dev`'s hostnames, and the reverse;
- neither Worker answers at a workers.dev or preview address;
- `test2`'s R2 key is refused on `dev`'s buckets;
- a `test2` request naming a `dev` bucket or a `dev` ntfy topic is refused;
- `dev`'s ntfy topic can't be read without a token, or with `test2`'s token;
- a `test2` job can't read `dev`'s models.

Reserving the `dev` ntfy topic needn't wait for phase 3.

## 9. Open questions

1. **Tool name**: `arti2ctl`, or something else?
2. **Customer hostnames**: will the operator put the Workers on a domain it owns, so each customer
   gets their own hostnames and Access application?  Without that, the Worker would have to map
   each user's email to a customer, and isolation would depend only on the code.
3. **Modal**: is one app per customer in the operator's workspace enough for chargeback, or does
   each customer need their own workspace (as this spec assumes)?
4. **RunPod's API**: confirm that it can set an endpoint's environment variables.  If not,
   `image set` checks them and the operator sets them in the console.
5. **Shared models**: should base models every customer may use go in an operator bucket that
   every customer's key can read but not write?
