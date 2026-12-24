# Arti2: instructions for Claude

Arti checks audio Bibles against their text. It trains a speech model on each recording,
transcribes the recording, and reports where the reading seems to differ from the text. People then
listen to each difference.

The person asking may not know Go. Explain causes in plain words, say what you verified and what you
did not, and prefer a small fix to a rewrite.

This repository is public. Never write account ids, customers' details, email addresses or secrets
in it.

## Where things are

- [README.md](README.md): how Arti works. Package comments (`doc.go`) explain each package.
- [README_SUPPORT.md](README_SUPPORT.md): start here for a failed or slow run.
- [README_CLE.md](README_CLE.md): the `article` command. [cmd/article/SPEC.md](cmd/article/SPEC.md):
  its design.
- [README_YAML.md](README_YAML.md): request files.
- `../arti_config`: the private configuration repository.

| Folder | What it does |
|---|---|
| `controller` | Runs a request's steps, in order |
| `request` | Decodes and validates requests |
| `input`, `read` | Fetch and parse audio and text |
| `cmd/delineation` | Timestamps: `mms_align`, `chapter_align` |
| `cmd/training/wav2vec2`, `cmd/training/validation` | Training, and the validation report |
| `cmd/speech_to_text/qa_align`, `filters` | Transcription, and removal of false differences |
| `cmd/output` | Compare, proofing and timestamp reports |
| `courier` | Saves a run; sends notifications |
| `Docker/handler.py`, `cmd/dispatch/modal` | Start a run on RunPod and on Modal |
| `web-cloudflare/runner`, `viewer` | The run and view pages |

Go controls everything. The AI steps are Python programs that Go starts once and talks to through
standard input and output. Each run has its own SQLite database, and modules share data only through
it.

## Ask before doing

- **Deploying:** `article config push`, `secrets push`, `access push`, `workers deploy`, `build`,
  `image set`, and any git push or tag. These affect real users. Read-only and safe:
  `article config check` and `article status`.
- **Committing.** The practice here is to commit a change only after seeing it work in a run.
- **Deleting** anything in a bucket, or code. Look at the git history first, and say who wrote it.

Never print a secret's value. Secrets are read from the environment first, then from the macOS
Keychain, so an old variable in the shell silently overrides the right value.

## Tests

**Do not run `go test ./...`, or a whole package without reading its tests.** Many tests are tools
that use real services:

- `courier`: sends email, ntfy and SQS messages, and writes a run to the Output bucket.
- `utility/s3_datastore`: writes to the Input and Output buckets.
- `utility/lang_tree/build`: rewrites a tracked file, `language_tree.hjson2`.
- `qa_align`: slow, and may download a model of several GB.
- `tests`, `read`, and the `main` folders: need local files, databases or a network.

These need no outside service, and are quick:

```bash
go test ./cmd/article/... ./request/... ./generic ./utility/diff ./utility/safe ./read/core ./cmd/output/compare_rpt
```

```bash
go test ./courier -run 'TestSendMailRecipients|TestEmailLinks'
```

Three tests in `cmd/speech_to_text/filters` (`TestFixBoundariesN1SKNSEC`, `TestFilterN1SKNSEC`,
`TestFindMissingWordsN1SKNSEC`) have failed since the JSON names in `generic/verse2.go` changed on
2026-11-14, because their files in `testdata` still use the old names. Until the files are updated,
those failures say nothing about the filters.

`cmd/output/compare_rpt/main/main_test.go` builds compare reports from real runs, and is how changes
to that report are reviewed. It reads the buckets.

## Decisions that must not be undone by accident

**The proofing scores are fixed.** In `utility/sequence_align`, characters that the transcript does
not have get a score of 1.0, and the proofing report marks deleted characters -0.1. This looks wrong
and is not. It was tested by planting errors in recordings, and found all of them. Do not change
these values, or how word scores are averaged. High scores for words missing from the transcript are
a known side effect.

**Missing a real error is worse than a false alarm.** Any change to filters, scoring or training must
be tested on datasets with known errors, and must still find all of them.

**The languages are new to every speech model.** Published accuracy figures for a base model do not
apply. What matters is how well it learns a new language from one New Testament.

**Known-error files are for tests only.** `*_Audio_Errors.csv` exists only for test datasets. Never
use it in training or proofing code.

**Runs vary.** Identical settings gave compare reports that differed by about 20%. One run cannot
show that a setting is better.

**How training chooses a model.** It runs all its epochs, and publishes the one with the lowest
error rate on verses cut as speech to text will cut them (`verse_gaps`, else `verse`), not the one
with the lowest overall error rate. Stopping early gave worse reports. See
`cmd/training/wav2vec2/early_stop.py`.

## Rules for the code

- **SQL:** put a query in the package that uses it. Changing a shared query in `db/db_adapter.go`
  has broken other packages, some of which run on a copy of the database with the text erased.
- **Times:** character, word and verse times are all measured from the start of the chapter. Do not
  add a verse's start time to a character's.
- **Requests** are decoded strictly: an unknown field is an error, so an older image refuses a
  request with a newer field. Install the image before using the field in a template.
- **Validation** also runs in the browser, as `validate.wasm`. After changing `request` or the
  file checks, rebuild it (`web-cloudflare/validate_wasm/README.md`) and deploy the run page.
- **Models** are stored as model base, then dataset name, then a version number. The latest version
  is used.
- **Output buckets** are never shared between customers. Input and Models buckets may be.
- **Requests name buckets** as `s3://Input/`, `s3://Output/` and `s3://Models/`, never by their real
  names.
- **Errors** are returned as `*log.Status`, nil for none, and are logged when they are made.
- **`legacy/`** is deprecated, but the controller still imports it for older request options. Do not
  extend it or delete it.
- **`filters` cannot be imported by `proofing_rpt`:** a test in `filters` imports `proofing_rpt`.
- **Spreadsheets** are checked in the browser only by name, on purpose, to keep `validate.wasm`
  small.
- **On a Mac (MPS),** the separate layer norm and the padding of validation batches in
  `cmd/training/wav2vec2` prevent wrong gradients and running out of memory. Keep them.

## Diagnosing a run

1. Get the customer, dataset and run number, then read the run's `status`, `log` and `request`.
2. Use the image tag in the log's `Run:` line, and read the code at that tag, not at `main`.
3. `WARN` lines are mostly normal output from Python.
4. A run with no saved output was stopped from outside. Look at RunPod or Modal, not at the code.
5. Check the cause against the run's data before proposing a fix, and say so if you could not.
