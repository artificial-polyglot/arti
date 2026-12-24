# article: arti cle (command line executive)

Configuration, deployment and customers.  The command is `article`.

Status: draft for review (third version: written as inputs, process and outputs).  Nothing here
is built yet.

Today the names of the original author's accounts are written into the code: the RunPod endpoint
id, the ntfy topic, the Modal URL, the Cloudflare subdomain and the bucket names.  Each deployment
step is a separate script.  This spec moves every setting into YAML files, kept in a private git
repository, `arti_config`, and replaces the scripts with one tool, `article`.

The spec has three parts:

- **Inputs** (section 2): every field of the configuration files, every secret, and the resources
  the operator creates by hand.
- **Process** (section 3): what `article` and the Workers do beyond copying a value from an input
  to an output: validation, lookups, generated files, checks at submission, and synchronization.
- **Outputs** (section 4): every place an input value ends up, such as a KV key, a Worker's
  `.toml`, a RunPod endpoint's environment or a job's input.

Each input field names the outputs it goes to (O1 to O9), and each output names the input fields
it comes from, so the two sections can be checked against each other.

Design choices:

- **Several customers.**  One organization may run arti as a service, where each customer has
  their own buckets, GPU endpoint and FCBH DBP key, and can't reach another customer's data.
- **One account per provider.**  One Cloudflare account, one RunPod account and one Modal
  workspace serve every customer, all run by the operator.  Each customer has their own RunPod
  endpoint and Modal environment within them (section 6).
- **A possible move to AWS.**  The Workers might become Lambda functions, with S3 for storage.
  The configuration is plain YAML, and what is Cloudflare-specific is kept in three small modules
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

The configuration files are not kept in the arti repository.  They name the operator's
accounts, endpoints and hostnames, and the customer files are client information that lists
users' email addresses.  They live in `arti_config`, a private repository of the
artificial-polyglot GitHub organization, checked out beside arti:

```
go2/
  arti/                       (public: code only)
    config.example/           (the same layout, with placeholder values and comments)
      operator.yaml
      customers/
        dev.yaml
  arti_config/                (private: github.com/artificial-polyglot/arti_config)
    operator.yaml
    customers/
      dev.yaml
      <customer>.yaml
```

- **Finding the folder.**  `article` reads the folder named by `--config-dir`, else
  `ARTI_CONFIG_DIR`, else `../arti_config` next to the arti checkout (found from the git root of
  the current directory).  If none exists it stops and says how to create one from
  `config.example/`.  It never falls back to `config.example/`.
- **Nothing secret.**  The private repository holds no secret values, only secret names
  (section 2.4).  Values stay in the credential store, so a leak of `arti_config` exposes account
  ids, hostnames and email addresses, but no keys.
- **The examples.**  `config.example/` documents every field and is what `config check` is tested
  against.  When a field is added to the code, it is added to `config.example/` in the same
  commit, and `config check` reports fields that the real files lack.
- **Changes are commits.**  The YAML in `arti_config` is the record of what is deployed.  Every
  push (`config push`, `access push`, `image set`, `build`) refuses to run if `arti_config` has
  uncommitted changes, unless given `--dirty`, and records the `arti_config` commit it pushed in
  KV (O1, `operator.config_commit`).  `build` writes the new tag to `operator.yaml`, and commits
  that one change in `arti_config` with the message `image vX.Y.Z`; it does not push it.
- **Access to the repository** is the operator's: only people who deploy need it.  Users of the
  run and view pages never see it.

### 2.2 operator.yaml

```yaml
docker:
  repository: garyngriswold/arti2
  image: v0.1.160                      # the tag "image set" installs unless given one
cloudflare:
  account_id: 0123abcd...
  kv_namespace_id: 89ab...             # the arti-config namespace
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
  workspace: WORKSPACE                 # the operator's Modal workspace
  gpu: RTX-PRO-6000
  registry_secret: ""                  # a Modal secret with the Docker Hub login; empty while the repository is public
runpod:
  registry: ""                         # RunPod's id for the Docker Hub credential; empty while the repository is public
ntfy:
  build_topic: arti2                   # build messages only
access:
  emails: [operator@example.org]       # the operator, allowed into every customer's pages
```

| Field | Meaning | Outputs |
|---|---|---|
| `docker.repository` | Docker Hub repository of the image | O4 image, O5 `ARTI_IMAGE`, used by `build` |
| `docker.latest` | The tag `build` last pushed; `build` writes it | `status`; a reminder of the newest tag |
| `cloudflare.account_id` | Cloudflare account | O2 `account_id`; used by every Cloudflare API call |
| `cloudflare.kv_namespace_id` | The `arti-config` namespace | O2 KV binding; `config push` writes to it |
| `storage.endpoint` | S3 API endpoint of R2 (or S3) | O1 `operator`; O4 and O5 `S3_ENDPOINT_URL` |
| `storage.region` | S3 region | O1 `operator`; O4 and O5 `S3_REGION` |
| `job.app_name` | Program the container runs | O1 `operator`; O6 `appName`, `ARTI_APP_NAME` |
| `job.timeout_minutes` | Run time limit | O1 `operator`; O6 `timeout_minutes`, `ARTI_TIMEOUT_MINUTES` |
| `pod.gpu`, `pod.min_cuda`, `pod.disk_gb` | The pod the run page creates | O1 `operator`; O6 pod request |
| `modal.workspace` | The Modal workspace | O1 `operator`; O9 log link; `image set` |
| `modal.gpu` | Modal GPU type | O5 `ARTI_MODAL_GPU` |
| `modal.registry_secret` | Modal secret with the Docker Hub login | O5 `ARTI_REGISTRY_SECRET` |
| `runpod.registry` | RunPod's id for the Docker Hub credential (Settings → Container Registry Auth; an endpoint's `registry`); empty while the repository is public | O4 the endpoint's registry credential, which pods copy |
| `ntfy.build_topic` | Topic for build messages | used by `build` only |
| `access.emails` | The operator's sign-in addresses (optional) | O7, in every customer's policy |

### 2.3 customers/\<customer\>.yaml

```yaml
customer: dev                          # must match the file name
image: v0.1.164                        # the tag image set installs; image set vX.Y.Z --customer dev writes it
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
  endpoint: gb0sb7j7fauouy             # this customer's endpoint in the operator's account
modal:
  environment: main                    # this customer's environment in the operator's workspace
  submit_url: https://WORKSPACE--arti-submit.us-east.modal.run   # as the first deploy prints it
```

| Field | Meaning | Outputs |
|---|---|---|
| `customer` | The customer's name, and the prefix of their secrets | O1 key names; O4 secret names; O6 pod names; O7 group name |
| `image` | The image tag this customer runs; customers may differ, so dev, staging and production are customers on their own versions | O4 image, O5 `ARTI_IMAGE`; `image set` writes it |
| `hostnames` | The run and view pages' hostnames | O1 `host:` keys; O2 routes; O7 application domains |
| `access.emails`, `access.email_domains`, `access.idp_groups` | Who may sign in; `idp_groups` is refused until a customer's identity provider is set up in Zero Trust | O7 policy rules |
| `buckets.input`, `.output`, `.models` | The customer's three buckets | O1 `customer:`; O6 `settings` |
| `platforms` | `runpod` (serverless), `pod`, `modal` | O1 `customer:`; O9 the page's choices |
| `runpod.endpoint` | The customer's serverless endpoint; pods copy its image and environment | O1 `customer:`; O9 log link; `image set` |
| `modal.environment` | The customer's Modal environment (`dev` uses `main`, the default) | O1 `customer:`; O9 log link; `image set` |
| `modal.submit_url` | The deployed app's submit URL | O1 `customer:` |

Notifications have no per-customer settings.  Recipients come from each request's `notify_ok`
and `notify_err` lists, which the customer's run-page templates provide.  Every job sends email
through the operator's one SMTP account, and ntfy messages through the operator's one ntfy token
(section 6).

### 2.4 Secrets

Secrets are inputs too, but only their names are in the files.  Their values are in the
credential store, set with `article secret set`.  A customer's secrets are named with the
customer as a prefix (`acme/FCBH_DBP_KEY`).  Only the FCBH DBP key is per customer: people inside
FCBH have a more privileged key than people outside, and there may be more than two.  Every other
secret is the operator's, one for all customers.

| Secret | Owner | Outputs |
|---|---|---|
| `DOCKERHUB_TOKEN` | operator | used by `build` only |
| `CLOUDFLARE_API_TOKEN` | operator | used by `config push`, `secrets push`, `workers deploy` |
| `CLOUDFLARE_ACCESS_TOKEN` | operator | an account token with only "Access: Apps and Policies Edit", used by `access push`, `config check` and `workers deploy` to read and write Access; if absent, `CLOUDFLARE_API_TOKEN` is used |
| `NTFY_API_TOKEN` | operator | O4, O5 (job messages); used by `build` (build messages) |
| `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_SENDER_EMAIL`, `SMTP_HOST_NAME`, `SMTP_HOST_PORT` | operator | O4, O5: one email account sends every job's notifications |
| `AUDIO_SIGN_SECRET` | operator | O3 (the view Worker's signed links) |
| `S3_ACCESS_KEY_ID`, `S3_SECRET_ACCESS_KEY` | operator | O3, O4, O5: one R2 key for every customer's buckets (section 6) |
| `REGISTRY_USERNAME`, `REGISTRY_PASSWORD` | operator | O5 `docker_account` secret, once the repository is private |
| `RUNPOD_API_KEY` | operator | O3 (the run Worker submits serverless jobs); used by `image set` |
| `RUNPOD_POD_KEY` | operator | O3 (the run Worker creates pods) |
| `MODAL_PROXY_KEY`, `MODAL_PROXY_SECRET` | operator | O3 (the run Worker submits to Modal) |
| `MODAL_TOKEN_ID`, `MODAL_TOKEN_SECRET` | operator | used by `image set` to deploy to Modal |
| `<c>/FCBH_DBP_KEY` | customer | O4, O5: the customer's FCBH Digital Bible Platform key |

### 2.5 Resources created by hand

These need high-privilege credentials or a human decision, so the operator creates them once.
`config check` verifies that each exists.

- The `arti-config` KV namespace (`wrangler kv namespace create arti-config`).
- One R2 API token with object read and write on every customer's buckets (`S3_*`).
- Per customer: the three buckets, added to that token's bucket list, and a CORS rule on the
  input bucket allowing `PUT` with `content-type` from each of its run pages' origins (3.14).
  Neither the R2 key nor the Cloudflare token may change a bucket's settings; `config check`
  tests the rule with the browser's preflight request, and prints the rule to paste if it fails.
- One RunPod account and one Modal workspace, with their API keys and tokens.
- Per customer: a serverless endpoint in the RunPod account, and an environment in the Modal
  workspace (`modal environment create <c>`).
- Per customer: hostnames on a domain the operator owns, with DNS and certificates (open
  question 1).  The `dev` customer may keep its workers.dev hostnames.
- One SMTP account, and an ntfy.sh account for the token.
- Per customer: an FCBH DBP key of the right privilege.

## 3. Process

Most values are copied unchanged from an input to an output.  This section covers everything
else.

### 3.1 Validation (`config check`, and the start of every push)

- Files are read with strict YAML decoding (`KnownFields(true)`, as request files are), so a
  misspelt field is an error.
- `customer` matches the file name.
- No hostname appears in two customers' files.  Input and models buckets may be shared between
  customers (within FCBH, groups that train and use the same models); an output bucket is never
  shared, in any role: it may not be another customer's input, output or models bucket.
- Every name in `platforms` has its section: `runpod` and `pod` need `runpod.endpoint`; `modal`
  needs `modal.environment` and `modal.submit_url`.
- No RunPod endpoint or Modal environment appears in two customers' files.
- Every secret the files call for exists in the credential store, checked without printing it.
- The resources in section 2.5 exist, and the image tag is on Docker Hub.
- **Drift**: each output (O1 to O7) is compared with what the files would produce, and every
  difference is reported.  `config check` changes nothing.

### 3.2 Secret names

A secret named `NAME` for customer `c` is looked up as `c/NAME`.  For `dev` only, the lookup
falls back to the unprefixed `NAME`, so today's Keychain entries keep working.  `article`
never prints a secret value.

### 3.3 Customer lookup by hostname

A Worker serving a request finds its customer from the request's hostname: KV `host:<hostname>`
gives the customer's name, and `customer:<name>` gives the record.  Records are cached in the
Worker for one minute, so a push takes effect within a minute without a redeploy.

`config push` writes one `host:` key per entry in `hostnames`.  With one customer, both Workers'
workers.dev hostnames map to `dev`.

### 3.4 Generating the Workers' .toml files (`workers deploy`)

`runner.toml` and `viewer.toml` are generated, then deployed with `wrangler deploy`.  They are
not edited by hand; each starts with a "generated by article" line.

- **Routes**: one custom-domain route per hostname, gathered from every customer's file (the run
  page's hostnames for `runner.toml`, the view page's for `viewer.toml`).  `workers_dev` and
  `preview_urls` are false, so every address goes through a customer's Access application.  The
  exception is `dev` while it still uses workers.dev hostnames.
- **Hostnames**: a hostname's first label names its Worker: `run.…` goes to the run Worker and
  `view.…` to the view Worker.  `config check` refuses any other.  A workers.dev hostname must
  be `<worker>.<subdomain>.workers.dev`, and turns on `workers_dev` instead of a route.
- **Secrets**: none in the file.  They are Worker secrets, set by `secrets push` (O3), and a
  deploy keeps them.  All of them are the operator's, so they don't change when a customer is
  added.  The routes do, so adding a customer means regenerating and redeploying the Workers, as
  well as `config push`.
- **Where**: each file is written beside its Worker's code (`web-cloudflare/viewer/viewer.toml`)
  and is not committed, because it holds the account and namespace ids.

### 3.5 Access synchronization (`access push`)

For each customer, `article` creates or updates, through Cloudflare's API (`--customer` for one):

- one reusable **Access policy**, `arti-<customer>`, allowing the operator's `access.emails` and
  the customer's `access` emails and email domains;
- one self-hosted **Access application**, `arti-<customer>`, covering the customer's custom-domain
  `hostnames` whole, whose only policy is that one.

A person in two customers' policies can reach both.  Adding a user is then "edit the file,
`access push`", with no redeploy.  Only differences are written, so a second push changes nothing.

- **workers.dev hostnames** are left out: the Worker's own workers.dev Access setting protects
  them, as before `access push`.  A customer with only workers.dev hostnames gets nothing.
- **Nothing is deleted.**  An application made by hand that also covers a customer's hostname,
  and an `arti-` application or policy no customer file produces, are reported (by `access push`
  and `config check`) for the operator to delete in the Zero Trust dashboard.
- **No exemption for signed links.**  Access can't look at a query string, and the view Worker
  serves `/file` without a signature to anyone Access lets through, so `/file` is not exempted:
  a `/file?…&sig=` link in a report downloaded before 3.14 still needs a sign-in.  Reports
  downloaded since carry presigned bucket URLs, which never reach the Worker.
- **`workers deploy` refuses** to deploy a Worker onto a custom hostname that no Access
  application covers whole (wildcards count), so a new customer's pages are never public.
- It uses `CLOUDFLARE_ACCESS_TOKEN`, an account token with only "Access: Apps and Policies Edit"
  (2.4).

### 3.6 Installing an image (`image set`)

- Each customer runs its own tag, its file's `image`.  With no tag, `image set` installs each
  customer's recorded tag (or only `--customer`'s), which also repairs an endpoint changed by
  hand.  A tag on the command line needs `--customer`, so one command never moves every
  customer, production included; it is installed, then written to that customer's file and
  committed in `arti_config` (not committed if the file already had changes).
- Checks that each tag is on Docker Hub.
- **RunPod**: writes the customer's container secrets as RunPod secrets named `<c>_NAME`, then
  sets the customer's endpoint's image and environment (O4).  Workers already
  started keep their old image, so `image set` sets the endpoint's maximum and minimum workers to
  0, waits until RunPod reports none, and restores them.  If a job
  is running, it leaves the workers alone and says so.
- **Modal**: updates the `arti` secret in the customer's environment (through a file only the
  operator can read, so no value is on a command line), writes the `modal.registry_secret`
  secret from `REGISTRY_USERNAME` and `REGISTRY_PASSWORD` if they are stored or else checks that
  it exists, then deploys the app there with the image tag (`modal deploy --env <environment>`,
  O5).
- Every secret is read before anything changes, so a missing one stops the whole run.
  The first deploy prints the submit URL, which the operator puts in `modal.submit_url`.

### 3.7 Building (`build vX.Y.Z`)

Builds and pushes the image, posts a message to `ntfy.build_topic`, and writes the tag to
`docker.latest` in `operator.yaml`, committing that change in `arti_config` (section 2.1).  It
installs nothing: `image set vX.Y.Z --customer <c>` moves a customer to the new tag.

- It refuses a tag that is not `vX.Y.Z`, or that is already on Docker Hub, so a tag an endpoint
  runs is never overwritten.
- It builds from the arti checkout that holds the current directory, and refuses to push an image
  holding a file named like a secret (`*.secret`, `*.secrets`, `.env`).
- It logs in to Docker Hub as the repository's namespace with `DOCKERHUB_TOKEN`, passed on
  standard input.  Without the token it uses docker's own stored login.  Before building, it asks
  Docker Hub's auth service whether the token may push, so a read-only token fails at once.
- Tags are looked up through the registry API with the same token, so a private repository works
  (`config check` too).
- It posts "Build vX.Y.Z finished" or "Build vX.Y.Z failed" with `NTFY_API_TOKEN`.
- If `operator.yaml` already had uncommitted changes (`--dirty`), the tag is written but not
  committed.

### 3.8 Checks when a run is submitted (run Worker)

Before submitting, the run Worker:

- refuses a platform not in the customer's `platforms`;
- refuses a request whose `s3://` paths name a real bucket rather than `Input`, `Output` or
  `Models` (section 3.9);
- sets the job's bucket names from the customer record (O6), ignoring any in the request.

These checks give a clear message before a run starts.  arti makes the same bucket check when it
reads the request (section 3.9).

### 3.9 Bucket names in requests

A request never names a real bucket.  Every `s3://` path in it (`audio_data`, `text_data`,
`database` and `compare.base_dataset`) starts with one of three bucket words, the names the
viewer's tabs already use:

| In the request | arti reads it from | Set from |
|---|---|---|
| `s3://Input/MyFolder/audio/*.mp3` | `FCBH_DATASET_IN_BUCKET` | `buckets.input` |
| `s3://Output/...` | `FCBH_DATASET_IO_BUCKET` | `buckets.output` |
| `s3://Models/...` | `FCBH_MODELS_BUCKET` | `buckets.models` |

- arti replaces the word with the job's bucket name once, when it reads the request, before
  validation and before any download.
- Any other bucket in an `s3://` path is an error, so a request can't reach another customer's
  data, or any bucket the job wasn't given.  S3 and R2 bucket names are lower case, so a
  capitalized word can never be mistaken for a real bucket.
- Writes are unaffected: arti already writes only to the job's output and models buckets.
- The run page's upload check writes `s3://Input/...` into the request for a dropped folder,
  instead of the `s3://arti-input/` it writes today (`input/precheck/validate.go`).
- Requests and templates hold no customer values, so one request runs unchanged for any
  customer, and on AWS.
- The validation in `validate.wasm` and the controller accepts the three words and refuses other
  bucket names, so the run page reports the error before upload.

A real bucket name is refused even when it is the job's own bucket.  (From stage 3 to stage 5
the job's own bucket was accepted, so the saved requests kept running while they were
converted.)

### 3.10 Bucket names in the container

`Docker/handler.py`, and the `run` function in `arti_modal.py`, set `FCBH_DATASET_IN_BUCKET`,
`FCBH_DATASET_IO_BUCKET` and `FCBH_MODELS_BUCKET` from the job's `settings` before starting the
program.  They accept only those three names; any other key is an error, so a job's input can't
change anything else about the container.  The Dockerfile does not set them, so a job that
brings none of them (no `settings`, and not a pod, whose environment has them, 3.11) is refused
at once instead of writing to a default bucket.

Secrets never travel in a job's input, because RunPod keeps each job's input and shows it in its
console and API.

`ARTI_VIEW_URL`, the address of the customer's view page, is part of the container's environment,
written by `image set` from the customer's `view.` hostname (its own, before a workers.dev one).
courier links to it in its emails.

### 3.11 Pods

For the `pod` platform, the run Worker reads the customer's serverless endpoint and creates a pod
with the endpoint's image, registry and environment, plus the job's own variables (O6).  So a
pod runs the same image, with the same secrets, as the customer's serverless jobs.  A pod has no
job input, so the bucket names go in its environment directly.  When the run ends, `handler.py`
terminates the pod with `RUNPOD_API_KEY`, the pod-scoped key RunPod sets in every pod.

### 3.12 Storage from the Workers

The Workers reach R2 through its S3 API, signing requests (SigV4) with the
operator's `S3_*` key, a Worker secret, at `storage.endpoint`.  Listing returns XML, which is parsed
into the shape the R2 binding returned.  Audio streams through the Worker with the browser's
`Range` header, so seeking still works.  Signed links (`sig`, `exp`) are checked by the view
Worker as now.

### 3.13 The run section

The platform comes from the request: a template sets `run.platform` (management picks the
platform, by cost, and wants it used consistently), and the page has no platform choice.  To run
elsewhere, a user downloads the request, edits `run.platform` and drops the file on the page.
The Worker refuses a request with no `run.platform`, or one naming a platform the customer isn't
offered (`platforms`).  A template with no processing steps needs no platform.

When it submits a request, the run Worker writes the top-level `run` section again, recording
where and how the request ran, keeping only `platform` from the section the request had (so a
user can't fake the rest).  Only the fields that apply to that platform are written:

| Field | runpod | runpod_pod | modal | From |
|---|---|---|---|---|
| `platform` | yes | yes | yes | the request's `run.platform`, from the template |
| `customer`, `submitted_by`, `submitted_at` | yes | yes | yes | the customer record, the Access email, the clock (UTC) |
| `image` | yes | yes | yes | the endpoint's image (RunPod); the customer's `image` in KV (Modal) |
| `config_commit`, `timeout_minutes` | yes | yes | yes | KV `operator` |
| `endpoint` | yes | yes | | `runpod.endpoint` |
| `environment` | | | yes | `modal.environment` |
| `gpu` | the endpoint's GPU pool | `pod.gpu` | `modal.gpu` | the endpoint, KV `operator` |

- Older builds decode requests strictly and refuse an unknown section, so the Worker adds it only
  when the image's tag is at least `RUN_SECTION_FROM` in `runner.js` (the first build that reads
  it).  On RunPod the image is read from the endpoint; for Modal it is the customer's KV record,
  which `image set vX.Y.Z --customer <c>` pushes after committing the tag.  For an older image
  the template's `run` section is removed.  If the serverless endpoint can't be read, the run goes
  ahead with only `run.platform`.
- arti treats the section as information only: it checks `platform`, and logs one line at the
  start of the run with the section, the build it is (`ARTI_VERSION`, which `build` bakes into
  the image), and the platform's id for the job (`ARTI_JOB_ID`, set by `handler.py` from the
  serverless job id and by `arti_modal.py` from the Modal call id; `RUNPOD_POD_ID` on a pod).
- The section stays in the request arti keeps, such as a model's `arti_request.yaml`.

### 3.14 Presigned transfers

Files go between the browser and the bucket directly, with presigned URLs the Workers make with
the operator's S3 key (SigV4 query signing, `shared/storage.js` `presign`).  They work alike on
R2 and S3, so nothing changes for an AWS install, where a Lambda's 6 MB body limit would
otherwise stop every upload and download.  The Workers carry no file bytes, so the free plan's
100 MB request body limit no longer bounds an upload.

- **Uploads (run page).**  `POST /api/upload-urls` returns a presigned `PUT` URL for each file,
  valid for an hour, and the page puts each file into Input with it.  This needs the input
  bucket's CORS rule (2.5).
- **Play and download (viewer).**  `/file?mode=play` and `mode=download` answer with a redirect
  to a presigned `GET` URL, valid for 6 hours; a download's URL sets
  `response-content-disposition` to the flattened filename.  The bucket serves Range requests for
  `<audio>` seeking itself.  An `<audio>` element and a navigation need no CORS.  `mode=show`
  (text preview) and `mode=open` (an HTML report, whose relative `/file` audio links need the
  viewer's origin) are still served by the Worker.
- **Downloaded reports.**  `/api/sign-audio-urls` fills each audio link with a presigned `GET`
  URL valid for 7 days (SigV4's longest), which plays without a sign-in.
- A presigned URL is a bearer credential for one object, until it expires.  The Worker makes
  one only for a signed-in user (Access), and only for a key in that customer's buckets.
- `AUDIO_SIGN_SECRET` checks only the `sig` links of reports downloaded before this; once those
  have expired (7 days after the last such download), the check and the secret can be removed.

## 4. Outputs

### O1. Workers KV, namespace `arti-config`

Written by `config push`; read by every Worker at run time (section 3.3).

| Key | Value | From |
|---|---|---|
| `operator` | `storage`, `job` and `pod` sections, `modal.workspace`, `modal.gpu`, and `config_commit` (the `arti_config` commit pushed) | operator.yaml, git |
| `customer:<c>` | `image` (`<repository>:<tag>`), `buckets`, `platforms`, `runpod.endpoint`, `modal.environment`, `modal.submit_url` | customers/\<c\>.yaml, `docker.repository` |
| `host:<hostname>` | the customer's name | `hostnames` |

### O2. The Workers' .toml files

Generated by `workers deploy` (section 3.4).

| File | Contents | From |
|---|---|---|
| `runner.toml` | name `run`, `account_id`, assets, one KV binding `ARTI_CONFIG`, routes or `workers_dev` | `cloudflare.*`, `hostnames` |
| `viewer.toml` | name `view`, `account_id`, one KV binding `ARTI_CONFIG`, routes or `workers_dev` | `cloudflare.*`, `hostnames` |

Neither file has R2 bindings, bucket names or secrets.

### O3. Worker secrets

Written by `secrets push`, from the credential store, with `wrangler secret bulk`, which reads
the values on standard input, so they are never in a command line or a file.  Each Worker gets
only the secrets it reads, as `env.NAME`.  Every Worker secret is the operator's.

| Secret | Read by |
|---|---|
| `S3_ACCESS_KEY_ID`, `S3_SECRET_ACCESS_KEY` | both Workers |
| `RUNPOD_API_KEY`, `RUNPOD_POD_KEY` | the run Worker |
| `MODAL_PROXY_KEY`, `MODAL_PROXY_SECRET` | the run Worker |
| `AUDIO_SIGN_SECRET` | the view Worker |

### O4. RunPod, the customer's endpoint

Written by `image set` through RunPod's v2 API (open question 2).  The endpoint's environment refers to RunPod secrets
(`{{ RUNPOD_SECRET_<name> }}`) rather than holding values, so the values are visible only in
RunPod's Secrets page.

| Where | Value | From |
|---|---|---|
| RunPod secrets | `S3_*`, `NTFY_API_TOKEN`, `SMTP_*`, shared by every endpoint | the operator's secrets |
| | `<c>_FCBH_DBP_KEY` | `<c>/FCBH_DBP_KEY` |
| Endpoint image | `<repository>:<image>` | `docker.repository`, the customer's `image` |
| Endpoint registry credential | `registry` | `runpod.registry`; `image set` also raises a container disk under 100 GB to 100 GB (the console can't) |
| Endpoint environment | `S3_ACCESS_KEY_ID`, `S3_SECRET_ACCESS_KEY`, `NTFY_API_TOKEN` | references to the shared secrets |
| | `S3_ENDPOINT_URL`, `S3_REGION` | `storage.endpoint`, `storage.region` |
| | `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_SENDER_EMAIL`, `SMTP_HOST_NAME`, `SMTP_HOST_PORT` | references to the shared secrets |
| | `FCBH_DBP_KEY` | a reference to `<c>_FCBH_DBP_KEY` |

### O5. Modal, the customer's environment

Written by `image set`.  Modal keeps secrets and apps per environment, so each customer's
environment has its own `arti` secret and `arti` app.

| Where | Value | From |
|---|---|---|
| Secret `arti` | the same variables as O4's endpoint environment, with their values | as O4 |
| Secret `docker_account` | `REGISTRY_USERNAME`, `REGISTRY_PASSWORD` | operator secrets, once the repository is private |
| App `arti`, at deploy | `ARTI_IMAGE` | `docker.repository`, the customer's `image` |
| | `ARTI_MODAL_GPU` | `modal.gpu` |
| | `ARTI_REGISTRY_SECRET` | `modal.registry_secret` |

### O6. Each job

Built by the run Worker for each run, from KV.

| Platform | Value | From |
|---|---|---|
| RunPod serverless and Modal: the job input | `request_yaml` | the user's request |
| | `appName`, `timeout_minutes` | `job.app_name`, `job.timeout_minutes` |
| | `settings.FCBH_DATASET_IN_BUCKET`, `settings.FCBH_DATASET_IO_BUCKET`, `settings.FCBH_MODELS_BUCKET` | `buckets.input`, `.output`, `.models` |
| Pod: the pod request | `name`: `arti-<c>-<user>-<time>`, so usage reports show the customer | `customer`, the user's email |
| | `gpu`, `minCudaVersion`, `disk` | `pod.gpu`, `pod.min_cuda`, `pod.disk_gb` |
| | `env`: the endpoint's environment, plus `ARTI_REQUEST_YAML`, `ARTI_APP_NAME`, `ARTI_TIMEOUT_MINUTES`, and the three bucket variables | O4, `job.*`, `buckets.*` |

### O7. Cloudflare Access

Written by `access push` (section 3.5).

| Object | Contents | From |
|---|---|---|
| Reusable policy `arti-<c>` | decision allow; include: the operator's emails, the customer's emails and email domains | operator `access.emails`, customer `access.*` |
| Application `arti-<c>` | self-hosted; destinations: the customer's custom-domain hostnames; session 24 h; hidden from the App Launcher; policy `arti-<c>` | `hostnames` |

### O8. The image and the Dockerfile

| Where | Value | From |
|---|---|---|
| Docker Hub | `<repository>:<tag>` | `build vX.Y.Z` |
| `operator.yaml` | `docker.latest` | `build` writes it back |
| `customers/<c>.yaml` | `image` | `image set vX.Y.Z --customer <c>` writes it back |
| `Docker/Dockerfile` | no bucket names: the three `FCBH_*_BUCKET` lines are removed | (section 3.10) |

### O9. The run page

Served by the run Worker's `/api/me`, from KV.

| Value | From |
|---|---|
| The platforms offered, which a request's `run.platform` must name | `platforms` |
| RunPod log link | `runpod.endpoint` |
| Modal log link | `modal.workspace`, `modal.environment` |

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
| `input/precheck/validate.go` | `artiInputBucket = "s3://arti-input/"` | `s3://Input/` (section 3.9) |
| `README_YAML.md`, saved requests, run-page templates | `s3://` paths with real bucket names | `s3://Input/`, `s3://Output/`, `s3://Models/` |

## 5. Moving to AWS

The design keeps this possible without promising it.  The inputs don't change; the process and
outputs change as follows.

| Piece | Cloudflare | AWS |
|---|---|---|
| Page logic | Workers | Lambda functions (Node), unchanged apart from the entry point |
| Entry point | `export default { fetch }` | An adapter turning a function-URL or API Gateway event into a `Request`, and the `Response` back |
| O1, read by `config.js` | Workers KV | SSM Parameter Store, or DynamoDB |
| O3 | Worker secrets, read as `env.NAME` | Lambda environment variables, or AWS Secrets Manager read once at start |
| `storage.js` | R2 through the S3 API | S3 through the same API: change `storage.endpoint` and `storage.region` |
| O7, read by `identity.js` | Cloudflare Access header | The identity header from an ALB with OIDC, or Cognito |
| O2 | wrangler `.toml` | Lambda configuration (a SAM or Terraform file, generated the same way) |
| Static pages | Workers assets | S3 and CloudFront |
| O4, O5 | RunPod, Modal | Unchanged; or AWS Batch job definitions if the GPUs move too |

The three modules (`config.js`, `storage.js`, `identity.js`) live in
`web-cloudflare/shared/`, and every Worker imports them.  Everything else in arti already works
with S3; `utility/s3_datastore` needs only to fall back to the default AWS credential chain (an
IAM role) when no S3 key is set.

## 6. Customer isolation

One customer must never see or change another customer's data, even through a bug in arti.  So
the separation rests, where it can, on credentials and rules that the providers enforce.  The
bucket words in requests (section 3.9) and the checks in section 3.8 add to them.

| Layer | What separates customers | Enforced by | Output |
|---|---|---|---|
| People | Each customer's hostnames have their own Access application | Cloudflare Access | O7 |
| Storage | A request can name only the job's own buckets; the Workers take buckets only from the customer record | arti (3.9), the Workers (3.3) | O1, O6 |
| Jobs | Each customer has their own RunPod endpoint and Modal environment, with their own secrets and cached files | RunPod, Modal | O4, O5 |
| Models | Each customer's trained models and templates are in their own models bucket, unless customers in one organization name the same one | the customer record | `buckets.models` |

All four are requirements for a second customer.  With only `dev`, none is needed yet.

**Notifications are not isolated.**  ntfy.sh topics are public: anyone who knows or guesses a
topic's name can read its messages.  So arti sends ntfy only the subject (`SUCCESS:` or
`FAILED:` and the dataset name) and the message, never the log or output files.  A failure
message still carries the error text, which can name files and paths.  Users are told this, and
choose ntfy only for messages that may be public.  Email is the private choice, sent through the
operator's one SMTP account to the addresses in the request, with links to the run's
files on the view page, behind sign-in, and no attachments.  A self-hosted ntfy server, with
reserved topics, is added only if a customer asks for it.

Isolation is between customers, not from the operator, who administers every account.

**One account per provider.**  Customers share one RunPod account and one Modal workspace, which
only the operator signs in to.  Each customer's endpoint and environment keep their secrets and
cached files apart, and usage reports give each endpoint's, pod's and app's costs for chargeback.
What customers share is the account's GPU and worker limits, its spending limit and its console:
one customer's large run can hold up another's.  A customer gets an account of their own only
if they must pay RunPod or Modal directly, sign in to the console themselves, or have capacity
guaranteed.  Their endpoint or environment then moves to that account, with its own keys, and
the rest of this spec is unchanged.

**One R2 key.**  Every customer's Workers and jobs use the operator's one R2 key, which reaches
every customer's buckets.  So storage isolation rests on arti's code (section 3.9), not on R2.
This is acceptable because only the operator signs in to RunPod and Modal, where copies of the
key are kept.  If a customer is ever given an account of their own, or a bug in 3.9 is a concern, switch to one key per customer, limited to that customer's buckets:
the secrets become `<c>/S3_*`, and nothing else in this spec changes.

**Sharing models.**  Customers within one organization may share a models bucket (and an input
bucket) by naming it in each file: for example an OBT customer using the models a QA customer
trains, named by Use Model.  Two customers training the same dataset name into one models bucket
would share its version numbers, so that is avoided.  Between organizations sharing is expected
to be rare, and there is no shared bucket: the operator copies the model's
version folder (`facebook-mms-1b/P2LBEBTI/00003`, with its `arti_request.yaml`) into the other
customer's models bucket, as the next version number there, under the dataset name that
customer's requests use.  `model_store` then finds it as it finds a model trained in that
bucket.  Alternatively the other customer retrains from the same source data and request.

Serverless workers keep their disk between jobs until they are scaled down, and neither RunPod
nor Modal documents erasing a disk before another customer's job uses the machine.  So
`handler.py` and `arti_modal.py` empty the data folder (`FCBH_DATASET_DB`: audio, text,
databases, downloaded adapters, temporary files) and delete the log file before and after every
run, on every platform.  A dataset run again is downloaded again.  Pods are also deleted after each
job.

A second customer doesn't need a second Cloudflare account.  One is needed only if a customer
must run their own Access policies or pay Cloudflare directly.  Zero Trust plans count users
across the whole organization (the free plan allows 50).

## 7. article commands

`article` is a Go program in `cmd/article`.  It runs `docker`, `wrangler` and `modal`, and
calls the Cloudflare and RunPod APIs directly.  Every command takes `--config-dir DIR`
(section 2.1); pushes also take `--dirty`.  Commands that act on customers take
`--customer NAME` (repeatable) or `--all`; with one customer, `dev` is the default.

| Command | Process | Writes |
|---|---|---|
| `config check` | 3.1 | nothing |
| `config push` | 3.1, 3.3 | O1 |
| `config get PATH` | prints one non-secret value (`customer.dev.runpod.endpoint`), for scripts | nothing |
| `secret set NAME [--customer c]` | prompts without echoing, stores in the credential store | 2.4 |
| `secrets push` | 3.2 | O3 |
| `access push` | 3.5 | O7 |
| `workers deploy` | 3.4; rebuilds `validate.wasm` if its source changed | O2, deployed |
| `build vX.Y.Z` | 3.7 | O8 |
| `image set [vX.Y.Z]` | 3.6 | O4, O5 |
| `status` | for each customer: the image on each platform, running jobs, page URLs | nothing |

The routine flow is: edit the YAML in `arti_config`, `config check` to see what would change,
commit, then the push that applies it.  Adding a user needs only `access push`; adding a customer needs `config push`,
`secrets push`, `access push`, `workers deploy` and `image set`.

## 8. Stages

`article` is built in five stages, then a sixth for several customers.  Each stage is usable on
its own, and leaves every platform working as before.  An old script stays until the command
replacing it has run successfully once.

Two things make this order work.  arti learns the bucket words (stage 3) before the run page
sends them (stage 5).  And until stage 5 the run Worker still submits jobs without bucket
`settings`, so the Dockerfile's `FCBH_*_BUCKET` lines and the real bucket names in requests stay
accepted until then.

**Stage 1: build.**
- `article` itself: finding the config folder (section 2.1), reading the YAML strictly, the
  credential store, and `secret set`.
- `config check` for `operator.yaml` (3.1).
- `build vX.Y.Z` (3.7), which writes the tag (then `docker.image`, now `docker.latest`) and
  commits it in `arti_config`.
- `arti_config` with `operator.yaml` and `customers/dev.yaml`, and `config.example/` in arti.
- Retires `Docker/build_image.sh`.  Images are still installed with `runpod_set_image.sh` and
  `modal_deploy.sh`.
- Test: build a tag and run it on each platform with the old scripts.

**Stage 2: viewer.**
- `config check` for the customer files, `config push` and `config get` (3.1, 3.3, O1); the KV
  namespace, created by hand (2.5).
- `secrets push` for the view Worker's secrets (3.2, O3).
- `workers deploy` for the view Worker only (3.4, O2).
- `access push` (3.5, O7), optional here; until then Access is edited in the dashboard.
- `web-cloudflare/shared/`: the customer lookup by hostname (3.3) and storage through the S3 API
  (3.12).  The view Worker moves to them and loses its R2 bindings.
- The `dev` record names today's buckets, so nothing else changes.  The run Worker keeps its
  constants and R2 bindings.
- Test: reports, the Output, Input and Models tabs, audio playback with seeking, and signed
  links all work as before.

**Stage 3: arti.**
- The bucket words in requests (3.9), in the `request`, `input` and `courier` packages and
  wherever else arti reads an `s3://` path; the same check in the controller and in
  `validate.wasm`.  The precheck constant becomes `s3://Input/`.
- Bucket names from the job's `settings` (3.10), in `handler.py` and `arti_modal.py`.
- Compatibility until stage 5: a real bucket name is accepted if it equals the job's own bucket
  for that word; and a job without `settings` keeps the buckets the Dockerfile sets.
- The run page's `validate.wasm` is not redeployed in this stage, so it still writes
  `s3://arti-input/` for uploads; arti accepts both.
- Test: on the Mac, a request using the words and an old request using real names; then build
  (stage 1), install with the old scripts, and run both on each platform.

**Stage 4: image set.**
- `image set [vX.Y.Z]` (3.6, O4, O5): the customer's RunPod secrets, the endpoint's image and
  environment, the workers restart, and the Modal secret and deploy.
- Retires `runpod_set_image.sh` and `modal_deploy.sh`.
- The endpoint's environment refers to `dev_FCBH_DBP_KEY`.  The old RunPod secrets
  `FCBH_DBP_KEY`, `S3_ENDPOINT_URL` and `S3_REGION` are no longer referred to, but deleting one
  in RunPod's console also removes the endpoint variable of the same name, whatever its value;
  if they are deleted, run `image set` again to restore the environment.
- Test: install a tag, run on each platform, and check that a running job's workers are left
  alone.

**Stage 5: runner.**
- The run Worker moves to `web-cloudflare/shared/` and KV, and loses its constants and R2
  bindings; `secrets push` and `workers deploy` cover it (O2, O3).
- The submission checks (3.8), the job's bucket `settings` from the customer record (O6), pods
  built from the endpoint's environment (3.11), and log links from KV (O9).
- The rebuilt `validate.wasm` writes `s3://Input/` for uploads.
- `status`.
- Then the stage 3 compatibility is removed: the saved requests and templates are converted, a
  real bucket name is refused, and the Dockerfile's `FCBH_*_BUCKET` lines are deleted, so a job
  without `settings` fails at once.  The retired command-line submission is deleted.
- Done in that step: `compare.base_dataset` is checked and resolved like the other `s3://`
  paths; `handler.py` and `arti_modal.py` refuse a job that brings no buckets; the request YAML
  in `tests/` and the report tests uses the bucket words; `cmd/dispatch/runpod/` and
  `run_modal.sh` are deleted, and the accuracy test writes request files for the run page
  instead of submitting them.
- Each customer's image tag moves from `operator.yaml` to its own file (`image`, 2.3, 3.6), so
  dev, staging and production can run different versions; `operator.yaml` keeps only
  `docker.latest`, the last build.  `status` flags an endpoint not on its customer's tag.
- Test: submit from the run page to each platform, with an upload and with a saved request; a
  request naming a real bucket is refused by the page and by arti.
- After stage 5, someone installing arti from GitHub copies `config.example/` to a private
  repository of their own, edits two YAML files and runs `config push`.

**Stage 6: several customers.**  Customer-prefixed secrets, customer hostnames, and the isolation
requirements of section 6.  Then add a second customer, `test2`, and check that:

- a `test2` user is refused at `dev`'s hostnames, and the reverse;
- neither Worker answers at a workers.dev or preview address;
- a `test2` request naming any real bucket, `dev`'s included, is refused, both by the run page
  and by arti;
- a `test2` job gets `test2`'s FCBH DBP key, not `dev`'s;
- a `test2` job can't read `dev`'s models, unless the two files name the same models bucket.

## 9. Open questions

1. **Customer hostnames**: will the operator put the Workers on a domain it owns, so each customer
   gets their own hostnames and Access application?  Without that, the Worker would have to map
   each user's email to a customer, and isolation would depend only on the code.
2. **RunPod's API** (answered in stage 4): the v2 REST API (`api.runpod.io/v2`) creates and
   updates secrets (`/account/secrets`; values are write-only) and sets an endpoint's `image`
   and `env` with one PATCH of `/serverless/<id>`.  The key needs secrets read/write as well as
   serverless read/write.
