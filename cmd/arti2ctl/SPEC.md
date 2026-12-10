# arti2ctl: configuration, deployment and customers

Status: draft for review (second version: configuration in Workers KV, storage through the S3
API).  Nothing here is built yet.

## 1. Purpose

Today the names of the original author's accounts are written into the code: the RunPod
endpoint id, the ntfy topic, the Modal URL, the Cloudflare subdomain and the bucket names.  Each
deployment step is a separate script.  This spec moves every setting into one configuration
record, read by every Worker from one place, and replaces the scripts with one tool, `arti2ctl`.

It is designed for two possible futures:

- **Several customers.**  One organization may run arti as a service, where each customer has
  their own buckets, GPU endpoint and notifications.
- **A move to AWS.**  The Workers might be rewritten as Lambda functions, with S3 for storage.
  The design keeps what is Cloudflare-specific in a few small modules, so such a move replaces
  those modules rather than the Workers' logic (section 10).

## 2. Scope

In scope:

- The configuration record, where it is stored, and how each component gets its values.
- Changing the Workers to read configuration from KV and to reach storage through the S3 API.
- Passing each job its bucket names.
- The `arti2ctl` commands for the operator.

Out of scope:

- **Submitting jobs from the command line.**  Users submit jobs only through the run page.
  `run_request.py`, `run_modal.sh` and `cmd/dispatch/runpod/runpod.go` are retired once the run
  page has replaced them.
- Self-service sign-up, a customer-facing admin site and billing.  Chargeback uses the usage
  reports that RunPod, Modal and Cloudflare already give for each endpoint, app and bucket.
- Creating cloud resources automatically.  The operator creates them by hand, and
  `arti2ctl config check` verifies that they exist.
- The AWS version itself.  Section 10 only keeps it possible.

## 3. Terms

- **Operator**: the organization that runs arti.  It owns the Docker Hub repository, the
  Cloudflare account and the build.  Today that is the original author.
- **Customer**: one organization whose users run arti.  With one installation there is one
  customer, called `dev`.
- **Image**: one Docker image, the same for every customer.  It never contains customer values.
- **Binding**: a Worker's built-in handle on a Cloudflare resource (`env.ARTI_INPUT`).  Unlike
  Zero Trust, which decides which *people* reach a Worker, a binding decides what the *Worker*
  can reach.  Bindings are fixed in each Worker's `.toml` when it is deployed.

## 4. Where configuration lives

| What | Master copy | Deployed copy | Read by |
|---|---|---|---|
| Non-secret settings | YAML files in git | Workers KV namespace `arti-config` | every Worker |
| Worker secrets | the operator's credential store | Cloudflare Secrets Store | every Worker |
| Container secrets | the operator's credential store | RunPod endpoint environment, Modal secret | the container |
| Container settings (bucket names) | the YAML customer file | KV, then each job's input | the container, for that job |

The rules:

- **The YAML files are the master.**  They are reviewed and kept in git.  `arti2ctl config push`
  validates them and writes them to KV.  Values are not edited in the Cloudflare dashboard: the
  next push would overwrite them, and `config check` reports any difference.
- **One KV namespace for everything.**  Every Worker binds the same namespace with the same line;
  it is the only configuration in a Worker's `.toml` apart from the Worker's name and assets.
- **No bucket bindings.**  Workers reach R2 through its S3-compatible API, using bucket names
  from KV and an R2 key from Secrets Store (section 7.2).  So bucket names exist only in the
  configuration record.
- **The container never reads KV.**  The run Worker puts the bucket names in each job's input
  (section 8).  The container needs no Cloudflare credentials.

## 5. The configuration record

### 5.1 Files

```
config/                       (this repository: the operator file and the dev customer)
  operator.yaml
  customers/
    dev.yaml
```

Real customers' files are client information.  They go in a private operations folder, given by
`--config-dir` or `ARTI_CONFIG_DIR`, with the same layout.

The files are read with strict YAML decoding (`KnownFields(true)`, as request files are), so a
misspelt field is an error.

### 5.2 operator.yaml → KV key `operator`

```yaml
docker:
  repository: garyngriswold/arti2
  image: v0.1.154                      # the tag "image set" installs unless given one
cloudflare:
  account_id: 0123abcd...
  kv_namespace_id: 89ab...             # the arti-config namespace
  workers_subdomain: arti2             # <worker>.<subdomain>.workers.dev
storage:
  endpoint: https://0123abcd....r2.cloudflarestorage.com   # S3 API endpoint; on AWS, empty
  region: auto                                             # on AWS, e.g. us-west-2
ntfy:
  build_topic: arti2-builds            # build messages only
```

### 5.3 customers/dev.yaml → KV key `customer:dev`

```yaml
customer: dev                          # must match the file name
hostnames: [run.arti2.workers.dev, view.arti2.workers.dev]   # how a Worker finds its customer
buckets:
  input:  arti-input
  output: arti-output
  models: arti-models
platforms: [runpod, modal]             # what the run page offers
runpod:
  endpoint: gb0sb7j7fauouy
modal:
  submit_url: https://WORKSPACE--arti-submit.modal.run
notify:
  smtp: true                           # whether jobs get SMTP credentials
  ntfy_topics: [arti2]                 # the reserved topics this customer's requests may use
```

Notification **recipients** come from each request's `notify_ok` and `notify_err` lists, which
the customer's templates provide.  An ntfy topic in those lists must be one of `ntfy_topics`
(section 9.5).

### 5.4 Finding the customer

A Worker serving a request looks up the customer from the request's **hostname**.  `config push`
also writes `host:<hostname>` → `<customer>` for each hostname.

With one customer, both Workers' workers.dev hostnames map to `dev`.  With several customers,
each customer gets their own hostnames, normally on a domain the operator owns
(`run.acme.example`), each with its own Cloudflare Access application.  Zero Trust then decides
which people reach which customer's pages.  Isolation comes from Access policies the operator
can see in the dashboard, not only from the Worker's code.

## 6. Secrets

### 6.1 In the operator's credential store

Read by `utility/secret`, from the macOS Keychain or Windows Credential Manager, with the
environment taking precedence.  A customer's secrets are named with the customer as a prefix
(`acme/RUNPOD_API_KEY`).  For `dev`, the lookup falls back to the unprefixed name, so today's
Keychain entries keep working.

| Secret | Owner | Copied to |
|---|---|---|
| `DOCKERHUB_TOKEN` | operator | — (used by `build`) |
| `CLOUDFLARE_API_TOKEN` | operator | — (used by `config push`, `secrets push`, `workers deploy`) |
| `NTFY_API_TOKEN` | operator | — (build messages) |
| `<c>/S3_ACCESS_KEY_ID`, `<c>/S3_SECRET_ACCESS_KEY` | customer | Secrets Store, RunPod endpoint, Modal secret |
| `<c>/RUNPOD_API_KEY` | customer | Secrets Store (the run Worker submits with it) |
| `<c>/MODAL_PROXY_KEY`, `<c>/MODAL_PROXY_SECRET` | customer | Secrets Store |
| `<c>/MODAL_TOKEN_ID`, `<c>/MODAL_TOKEN_SECRET` | customer | — (used by `image set` to deploy) |
| `<c>/NTFY_API_TOKEN`, `<c>/SMTP_*`, `<c>/FCBH_DBP_KEY` | customer | RunPod endpoint, Modal secret |
| `AUDIO_SIGN_SECRET` | operator | Secrets Store (the view Worker's signed links) |

Each customer's R2 key is limited to that customer's own buckets.  This is the main guarantee
that one customer's jobs and pages can't reach another's data, even through a bug.

### 6.2 In Cloudflare Secrets Store

One account-level store that every Worker binds, the same way it binds the KV namespace.
Secret names follow the same `<customer>/NAME` pattern.  `arti2ctl secrets push` copies them
from the credential store; `arti2ctl` never prints a secret value.

## 7. The Workers

### 7.1 Structure

The Workers' code is split into **handlers**, which are the pages' logic and contain nothing
specific to Cloudflare, and four small **platform modules**:

| Module | Job | Cloudflare implementation |
|---|---|---|
| `config.js` | Returns the customer record for a request | KV: `host:<hostname>`, then `customer:<name>`, cached for a minute |
| `secrets.js` | Returns a named secret for the customer | Secrets Store binding |
| `storage.js` | get, put, head, list, delete, and streaming ranges for audio | S3 API with SigV4 signing (the `aws4fetch` library, or a short signer of our own) |
| `identity.js` | Returns the signed-in user's email | The `Cf-Access-Authenticated-User-Email` header |

The modules live in `web-cloudflare/shared/`, and every Worker imports them.  Wrangler bundles
imported files when it deploys, so they are written once.

### 7.2 Storage through the S3 API

Every R2 call in the Workers moves from a binding (`env.ARTI_INPUT.get(key)`) to
`storage.get(record.buckets.input, key)`.  There are about 20 binding references and 33 calls in
`viewer.js`, `r2_list.js`, `runner.js` and their helpers.

Points to handle:

- **Listing** returns XML from the S3 API.  `storage.list` parses it into the same shape the
  binding returned, so `r2_list.js` changes little.
- **Audio** keeps working as now: `/file` streams the object back.  It passes on the browser's
  `Range` header, so seeking within an audio file still works.
- **Signed links** (`sig` and `exp`) are unchanged; they are checked by the Worker, not by R2.
- **Uploads** from the run page are streamed through the Worker as now.

### 7.3 What changes for users

Nothing.  The URLs, the Zero Trust login, reports and audio playback work as they do today.

## 8. Jobs

The run Worker builds the job from the customer record.  The job input gains one field:

```json
{ "request_yaml": "...", "appName": "/app/arti2", "timeout_minutes": 1000,
  "settings": { "FCBH_DATASET_IN_BUCKET": "arti-input",
                "FCBH_DATASET_IO_BUCKET": "arti-output",
                "FCBH_MODELS_BUCKET": "arti-models" } }
```

`Docker/handler.py`, and the `run` function in `arti_modal.py`, set those environment variables
before starting `arti2`.  They accept **only those three names**; any other key is an error, so a
job's input can't change anything else about the container.  The Go code is unchanged: it
already reads its buckets from these variables.

The `FCBH_*_BUCKET` lines are removed from the Dockerfile, so a job without settings fails at
once instead of writing to a default bucket.

Secrets don't travel in the job input, because RunPod keeps each job's input and shows it in its
console and API.  They stay in the endpoint's environment and the Modal secret.

## 9. Customer isolation

One customer must never see or change another customer's data, even through a bug in arti.  So
the separation rests on credentials and access rules that the cloud providers enforce.  Checks in
arti's own code are a second layer: they turn a refusal into a clear message before a run starts,
but nothing depends on them alone.

### 9.1 The requirements

| Layer | What separates customers | Enforced by |
|---|---|---|
| People | Each customer's hostnames have their own Access application, allowing only that customer's users | Cloudflare Access |
| Storage | Each customer's R2 key is limited to that customer's buckets | R2 |
| Jobs | Each customer has their own RunPod account and Modal workspace, holding that customer's container secrets | RunPod, Modal |
| Notifications | Each customer's ntfy topics are reserved, readable only with that customer's token | ntfy.sh |

All four are requirements for a second customer, not options.  With one customer (`dev`) none of
them is needed yet, except that the ntfy topic should be reserved now (section 9.5).

### 9.2 People: Cloudflare Access

One Cloudflare account and one Zero Trust organization serve every customer.  A second customer
does not need a second account.  For each customer, the operator creates:

- an **Access group**, `<customer>-users`, listing that customer's users by email, or by a group
  in their identity provider;
- one **Access application** covering that customer's hostnames (`run.acme.example`,
  `view.acme.example`), whose policy allows only that group.

A person in two customers' groups can reach both customers' pages.  The operator is in every
group.

The Workers must be reachable only through those hostnames.  Their `workers.dev` addresses and
preview URLs are turned off (`workers_dev = false`, `preview_urls = false`), so no address skips
Access; `config check` verifies this.  The customer a Worker finds from the hostname (section 5.4)
is then always the customer whose Access application let the user in.  This needs hostnames on a
domain the operator owns (open question 2): a `workers.dev` address is one per Worker, not one
per customer.

A second Cloudflare account is needed only if a customer must run their own Access policies or
pay Cloudflare directly.  Zero Trust plans count users across the whole organization (the free
plan allows 50), so the plan is chosen by the total of every customer's users.

### 9.3 Storage

- Each customer has their own three buckets: input, output and models.
- Each customer has one R2 API token, with object read and write on those three buckets only.
  The Workers use it for that customer's pages (`<c>/S3_*` in Secrets Store), and the container
  gets it from that customer's endpoint and Modal secret.
- The run Worker checks that every `s3://` path in a request (`database`, `audio_data`,
  `text_data` and any other) is in one of the customer's buckets, and refuses the request
  otherwise.  It also sets the job's bucket names from the customer record, ignoring any in the
  request.  A path that got past this check would still be refused by R2, since the job only has
  that customer's key.

### 9.4 Jobs

- **RunPod.**  Each customer has their own RunPod account.  It holds their endpoint, their RunPod
  secrets (R2 key, ntfy token, SMTP, `FCBH_DBP_KEY`) and the pods created for their jobs.  The run
  Worker submits with `<c>/RUNPOD_API_KEY`, which reaches only that account.  A pod's environment
  is copied from that customer's endpoint, so it gets that customer's secrets and no one else's.
  If customers shared one RunPod account, the runner would have to pick each pod's secrets by
  name, and isolation would again depend only on the runner's code.
- **Serverless workers keep files between jobs.**  A worker keeps `/workspace` (cached models and
  downloaded data) from one job to the next.  Because an endpoint serves one customer, those
  files are only ever that customer's.  Pods are deleted after each job.
- **Modal.**  Each customer has their own Modal workspace, with their own secret and app (open
  question 3).
- **The image** is shared.  It contains no customer values (section 3).

### 9.5 Notifications

ntfy.sh topics are public unless reserved.  Today the `arti2` topic can be read without a token,
so anyone who guesses its name can read every job's message and its log attachment.

- Each customer's topics are reserved, so only that customer's token can read or publish to
  them.  Reserving topics needs a paid ntfy.sh account, or a self-hosted ntfy server.
- The customer record lists the customer's topics (`notify.ntfy_topics`, section 5.3).  The run
  Worker refuses a request whose `notify_ok` or `notify_err` names any other ntfy topic.
- Email goes out through the customer's own SMTP account to the recipients in the request, as
  it does now.

### 9.6 Models

Trained models are stored by dataset (`facebook-mms-1b/P2LBEBTI/00001`), so two datasets in one
language no longer collide.  But dataset names are not unique between customers, and older
models are still stored by language (`facebook-mms-1b/lbe/00018`).  With a shared models bucket,
two customers could load, and publish over, each other's models.  So each customer's trained models, and their run-page templates, go in that customer's
own models bucket.  Base models that every customer may use (open question 5) would go in a
separate bucket of the operator's, which every customer's key can read but not write.

### 9.7 The operator

Isolation is between customers, not from the operator.  The operator administers every account
and can read everything in them.  RunPod keeps each job's input and shows it in its console, which
is one reason secrets never go in the job input (section 8).

### 9.8 Testing it

Phase 3 adds a second customer, `test2`, and checks that:

- a `test2` user is refused at `dev`'s hostnames, and the reverse;
- `dev`'s Workers have no `workers.dev` or preview address;
- `test2`'s R2 key is refused on `dev`'s buckets;
- a request on `test2`'s run page naming a `dev` bucket or a `dev` ntfy topic is refused;
- `dev`'s ntfy topic can't be read without a token, or with `test2`'s token;
- a `test2` job can't read `dev`'s models.

## 10. Moving to AWS

The design keeps this possible without promising it.  What each piece would become:

| Piece | Cloudflare | AWS |
|---|---|---|
| Handlers (page logic) | Workers | Lambda functions (Node), unchanged apart from the entry point |
| Entry point | `export default { fetch }` | A small adapter turning a Lambda function URL or API Gateway event into a `Request`, and the `Response` back |
| `config.js` | Workers KV | SSM Parameter Store, or DynamoDB |
| `secrets.js` | Secrets Store | AWS Secrets Manager |
| `storage.js` | R2 through the S3 API | S3 through the same API: change the endpoint and region in `operator.yaml` |
| `identity.js` | Cloudflare Access header | The identity header from an ALB with OIDC, or Cognito |
| Static pages | Workers assets | S3 and CloudFront |
| Container secrets | RunPod endpoint, Modal secret | Unchanged; or AWS Batch job definitions if the GPUs move too |
| `arti2ctl config push` | Writes KV | Writes Parameter Store |

Choosing the S3 API for storage is what makes this cheap: the same code talks to R2 and S3.
Bindings, which Lambda has no equivalent for, are no longer used.

Everything else in arti already works with S3: `utility/s3_datastore` supports both (section 12
covers its one change).

## 11. arti2ctl commands

`arti2ctl` is a Go program in `cmd/arti2ctl`.  It runs `docker`, `wrangler` and `modal` for those
steps and calls the Cloudflare and RunPod APIs directly.  Commands that act on customers take
`--customer NAME` (repeatable) or `--all`; with one customer, `dev` is the default.

| Command | What it does |
|---|---|
| `config check` | Validates the files; checks that every secret they need exists, without printing it; checks that the buckets, KV namespace, RunPod endpoint and Workers exist; reports differences between the files and KV. Changes nothing. |
| `config push` | Validates, then writes `operator`, `customer:<c>` and `host:<h>` keys to KV |
| `config get PATH` | Prints one non-secret value (`customer.dev.runpod.endpoint`), for scripts |
| `secret set [--customer c] NAME` | Prompts for a value without echoing it and stores it in the credential store |
| `secrets push` | Copies Worker secrets to Secrets Store |
| `workers deploy` | Rebuilds `validate.wasm` if its source changed, then deploys every Worker |
| `build vX.Y.Z` | Replaces `Docker/build_image.sh`; records the tag in `operator.yaml` |
| `image set [vX.Y.Z]` | RunPod: sets the endpoint's environment and image, then restarts idle workers (as `runpod_set_image.sh` does). Modal: updates the customer's Modal secret and deploys. |
| `status` | For each customer: the image on each platform, whether jobs are running, and the page URLs |

## 12. Changes to existing code

| File | Change |
|---|---|
| `web-cloudflare/shared/` (new) | `config.js`, `secrets.js`, `storage.js`, `identity.js` |
| `web-cloudflare/viewer/*.js` | R2 calls through `storage.js`; bucket names from the record (replacing the literals at `viewer.js:48–50`) |
| `web-cloudflare/runner/runner.js` | `RUNPOD_ENDPOINT` and `MODAL_SUBMIT_URL` constants replaced by the record; the job input gains `settings`; the platforms offered come from the record |
| `web-cloudflare/runner/public/runner_client.js` | Gets the offered platforms from `/api/me`; the saved request's header names the page's host |
| `web-cloudflare/*/*.toml` | R2 bindings and vars removed; the KV and Secrets Store bindings added |
| `Docker/handler.py`, `cmd/dispatch/modal/arti_modal.py` | Set the three bucket variables from `settings`, rejecting any other key |
| `Docker/Dockerfile` | Remove the `FCBH_*_BUCKET` `ENV` lines |
| `utility/s3_datastore` | If no S3 key is set, use the default AWS credential chain (an IAM role); needed only on AWS |
| `utility/secret` | Customer-prefixed names, with the fallback for `dev`; a `Set` function |
| `Docker/build_image.sh`, `cmd/dispatch/runpod/runpod_set_image.sh`, `cmd/dispatch/modal/modal_deploy.sh` | Replaced by `arti2ctl` commands, then deleted |
| `run_request.py`, `runpod.go`, `run_modal.sh` | Retired |
| `README_SETUP.md` | Rewritten around `arti2ctl` |

## 13. Phases

Each phase is usable on its own.  An old script stays until the command replacing it has run
successfully once.

**Phase 1: one installation, configuration in one place.**

1. Add `config/operator.yaml` and `config/customers/dev.yaml`, and `arti2ctl` with `config check`,
   `config push` and `config get`.
2. Create the `arti-config` KV namespace and push the configuration.
3. Add `web-cloudflare/shared/`.  Move the Workers to KV and the S3 API, and remove their bindings
   and constants.  Test that reports, audio playback, uploads and submission work as before.
4. Add `settings` to the job input, handle it in `handler.py` and `arti_modal.py`, and remove the
   bucket lines from the Dockerfile.
5. Make the scripts read the endpoint id and ntfy topic with `arti2ctl config get`.

After phase 1, someone installing arti from GitHub edits two YAML files and runs
`config push`, instead of looking for the original author's names in the code.

**Phase 2: one tool.**  `secret set`, `secrets push`, `workers deploy`, `build`, `image set` and
`status`; then delete the three scripts and the retired command-line submission.

**Phase 3: several customers.**  The requirements of section 9: customer-prefixed secrets, R2
keys limited to each customer's buckets, customer hostnames with their own Access applications,
a RunPod account and Modal workspace per customer, reserved ntfy topics, and per-customer models
buckets.  Then the tests in section 9.8, with a second customer.  Reserving the `dev` ntfy topic
needn't wait for phase 3.

## 14. Open questions

1. **Tool name**: `arti2ctl`, or something else?
2. **Customer hostnames**: is the operator willing to put the Workers on a domain it owns, so each
   customer gets their own hostnames and Access application?  Without that, the Worker would
   have to map each user's email to a customer, and isolation would depend only on the code.
3. **Modal**: is one Modal app per customer, in the operator's workspace, enough for chargeback?
   Or does each customer need their own workspace?
4. **RunPod's API**: confirm that it can set an endpoint's environment variables.  If not,
   `image set` checks them and the operator sets them in the console.
5. **Shared models**: should any models stay in one bucket that every customer can read?
