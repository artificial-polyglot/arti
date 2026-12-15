# runner

The arti run form at `https://run.arti2.workers.dev`.

A user drops a dataset's folder and picks a template; the page builds the request, validates it
with arti's own validation (validate.wasm), uploads the folder to arti-input, and starts the run on
RunPod or Modal.

## How a run is built

- **Folder.** The dropped folder is uploaded to `arti-input/<folder name>/` with its structure
  unchanged (hidden files such as `.DS_Store` are skipped).  Each file goes straight from the
  browser to the bucket with a presigned PUT URL from `POST /api/upload-urls`, so no file passes
  through the Worker; the input bucket's CORS rule must allow this page's origin (`article config
  check` tests it, cmd/article/SPEC.md 3.14).  If that folder is already in
  arti-input, the page asks before deleting it and uploading in its place.
- **Existing dataset.** Instead of dropping a folder, the user can choose one of arti-input's
  top-level folders.  Its file list comes from the Worker and its text files are fetched for
  validation; nothing is uploaded or replaced, and the button reads Run.  With a template that has
  no processing steps there is nothing to do, so the button is disabled.
- **Identifying fields.** `dataset_name` is the one Ident (`[NOPS]` + digit + 6, e.g. N2MGUPNG)
  found in the folder names.  `username` is the part of the Zero Trust email before `@`.
  `language_iso` is `dataset_name[2:5]` in lower case, and stays editable.  `audio_data` and `text_data` are
  `s3://arti-input/<folder>/*.<ext>` for the one folder holding the audio (.mp3 or .wav) and the one
  holding the text (.usx or .SFM).
- **Template.** `arti-models/templates/*.yaml` holds the rest of the request.  The identifying
  fields are set on the parsed template.  A folder or a dataset in Input always gets
  `is_new: true` and no `database`, whatever the template says: a database can only come in a
  dropped request file (`database.aws_s3` with `is_new: false`).  A template whose text_data sets `no_text: true` needs no
  text files (likewise audio_data `no_audio`).  A template with only identifying fields (for example
  just `is_new: true`) has no processing steps: the page uploads and starts nothing.
- **Use model** is the dataset whose trained model the run uses, filled with the dataset name.
  For a template (or request file) that does no training it is editable: for OBT, the closely
  related language's dataset whose model was trained.  Its list offers the datasets with a
  trained `training2.model_base` model in Models (GET /api/models), and the hint says when the
  name has none there; that does not stop the run, since an older model kept in a language folder
  is not listed.  The request has `use_model` only when it names another dataset.  For a template
  that trains (`num_epochs` set) the field is greyed out: training uses its own dataset's model.
- **Redo training**, when ticked, sets `redo_training: true` in the template's `training2` (or
  `training`) section; unticked, the template's own value stands.  It is disabled for a template
  that does no training.
- **Validation.** A JSON copy of the request, the audio filenames and the text files' content go
  to `ValidateAll` in validate.wasm, which runs arti's request, filename and text checks.  Unknown
  fields are errors, as in arti.  Nothing is uploaded until there are no errors.
- **Platform.** The request's `run.platform`, from the template (or the dropped request file), is
  shown read-only, and the Worker submits there.  A request with processing steps and no
  `run.platform`, or naming a platform this customer isn't offered, is an error.  To run
  elsewhere: Download request, edit `run.platform`, drop the file.
- Notify OK, Notify error and the template are remembered in the browser's localStorage; the first
  time, both notify fields are the user's email and `ntfy/arti2`.

## Files

- `runner.toml` - Worker config: the `public/` assets, and R2 bindings `ARTI_INPUT` and
  `ARTI_MODELS`.
- `runner.js` - the Worker's `/api/*`: who is signed in, templates, folder check and delete,
  upload, submit.  `RUNPOD_ENDPOINT` and `MODAL_SUBMIT_URL` are the run destinations; RunPod pod
  creates a pod per run (`POD_GPU`, `POD_DISK_GB`) from the endpoint's image and environment.
- `public/index.html`, `public/runner_client.js` - the page.
- `public/validate.wasm`, `public/wasm_exec.js` - built from `../validate_wasm` (see its README);
  `wasm_exec.js` is TinyGo's (`/usr/local/tinygo/targets/wasm_exec.js`) and must match the TinyGo
  that built the wasm.
- `public/js-yaml.min.js` - js-yaml 4.1.0 (MIT), parses templates and writes the request YAML.

## Setup, once

- Zero Trust: protect `run.arti2.workers.dev` (Worker, Settings, Domains & Routes, Cloudflare
  Access).  The Worker refuses `/api/*` without an Access identity.
- Secrets, which the page never sees:

  ```
  wrangler secret put RUNPOD_API_KEY -c runner.toml   # a RunPod key with job access only
  wrangler secret put RUNPOD_POD_KEY -c runner.toml   # a RunPod key with pods:write and serverless read
  wrangler secret put MODAL_KEY -c runner.toml        # a Modal proxy auth token (Settings, Proxy Auth Tokens)
  wrangler secret put MODAL_SECRET -c runner.toml
  ```

- RunPod pod: no setup.  When the run ends, `Docker/handler.py` terminates the pod with
  `RUNPOD_API_KEY`, the pod-scoped key RunPod sets in every pod.  If that fails, the pod waits,
  and is billed, until it is terminated in the console.
- Modal: deploy the app once with `cmd/dispatch/modal/modal_deploy.sh <tag>` and put the printed
  `submit` URL into `MODAL_SUBMIT_URL` in runner.js.

## Releasing a new arti image

`Docker/build_image.sh`, then `cmd/dispatch/runpod/runpod_set_image.sh <tag>` for
RunPod (serverless and pods) and `cmd/dispatch/modal/modal_deploy.sh <tag>` for Modal.

## Local dev

```
wrangler dev -c runner.toml
```

On localhost there is no Access, so the user is `dev@localhost`, and R2 is wrangler's local
simulation; put a template there with
`wrangler r2 object put arti-models/templates/QA.yaml --local --file QA.yaml -c runner.toml`.

## Deploy

```
wrangler deploy -c runner.toml
```
