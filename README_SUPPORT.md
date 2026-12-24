# Supporting Arti2

This guide is for the person who helps users when something goes wrong, and for the operator who
keeps Arti2 running. It does not assume that you know Go. It says where to look, what the common
failures mean, what to do, and when to ask a developer.

Other guides: [README_USER.md](README_USER.md) for the web pages,
[README_CLE.md](README_CLE.md) for the `article` command, [README_SETUP.md](README_SETUP.md) for
installing from scratch, and [README_YAML.md](README_YAML.md) for request files. If you use Claude
Code, open it in this folder: it reads [CLAUDE.md](CLAUDE.md), which holds the rules and decisions
behind the code.

This guide describes the installation on Cloudflare, RunPod and Modal. An installation on other
services, such as AWS, needs its own version of sections 4 to 6 and 8.

## 1. How a run travels

Knowing which part failed is most of the work.

1. **The run page** (a Cloudflare Worker) checks the files in the user's browser, uploads them to
   the customer's Input bucket, and submits the request.
2. **RunPod or Modal** starts a container from the Arti image on a machine with a GPU.
3. **The container** reads the text and audio, aligns them, trains a model if asked, transcribes,
   and writes the reports into a new numbered run in the Output bucket. A new model is saved in the
   Models bucket as soon as training ends.
4. **Notifications** are sent, by email or ntfy.
5. **The view page** (another Worker) shows what is in the buckets.

Results are saved only at the end of step 3, whether the run succeeded or failed. **If the
container is stopped from outside, there is no saved run, no log on the view page, and no email.**
Silence does not mean that a run is still working.

## 2. First five minutes

Ask the user for the dataset name, the time they started the run, and what they saw. Then:

1. **Is there a run on the view page?** Open *Output*, choose the dataset and the latest run, and
   click *Details*. *Status* shows `OK`, or the error. *Show* the log.
2. **If there is no new run,** it is still working, waiting for a GPU, or was stopped. Check:

   ```bash
   article status
   ```

   This shows the jobs running and queued, and the image each customer runs. It does not list
   RunPod pods; look for those in the RunPod console, under Pods. The platform's own console also
   has the container's log while it runs.
3. **Does the configuration match what is deployed?** This changes nothing:

   ```bash
   article config check
   ```
4. **Did anything change?** A new image, a changed template, new secrets, or an expired card is a
   more likely cause than a fault in code that worked yesterday.

Before you change anything, note the run number, and keep the log. Do not delete a failed run until
the problem is understood.

## 3. Reading the log

The error is usually near the end. Start with the first `ERROR` line, not the last: later errors are
often its consequences. `WARN` is **not** a sign of trouble: everything the Python programs print,
including normal training progress, is logged as `WARN`.

A normal run that trains a model shows these lines, in this order:

| Line contains | Meaning |
|---|---|
| `Run: arti=v0.1.173 platform=...` | Which image ran, and where |
| `Load audio files.` | Downloading from the Input bucket |
| `Read or create audio timestamp data.` | Aligning the text with the audio |
| `Train` and the language code | Preparing samples, then training |
| `Starting epoch 1/32` | One line per epoch, evenly spaced |
| `Stopping after epoch 32: ... published epoch 19` | Training ended; the best epoch was kept, which need not be the last |
| `Perform speech to text.` | Transcribing |
| `qa_align timing: ...` | Progress, about every 1000 clips |
| `Generate output.` | Writing the reports |
| `Duration` | Finished |

**What is normal.** A New Testament that trains a model takes about two to four hours. As an
example, one run of the four Gospels, which reused earlier timestamps, took 1 hour 22 minutes on an
RTX PRO 6000: about 2 minutes an epoch, and about 15 ms a clip in the `qa_align timing` lines.
Speed varies between machines, so compare with earlier runs of a similar size.

## 4. Symptoms and what to do

### The user cannot sign in

- Their address must be in the customer's `access` list in `arti_config`. Add it, commit, then
  run `article access push`.
- The code email can be in the junk folder. Codes expire, so ask for a new one.

### The run page lists problems, or will not start

- *Problems after Check* are about the user's files or fields. The message names the file. The
  usual causes are a file name that does not follow FCBH's naming, and broken USX.
- *Upload fails at once for every file*: probably the Input bucket's CORS rule. `article config
  check` tests it, and prints the rule to paste.
- *No templates*: the customer's Models bucket has no `templates/` folder (README_SETUP.md,
  section 7).
- *`... is not set on the run Worker`*: run `article secrets push run`.

### The run failed

| The error says | Cause | What to do |
|---|---|---|
| `field ... not found in type request...` | A misspelled field, or an image older than the template | Correct the template, or install the image it was written for |
| `StatusCode: 404`, `NoSuchKey`, `Could not get object` | A path in the request does not exist. Upper and lower case matter | Compare the path with the view page |
| `the job has no Input bucket`, `the job has no buckets` | Not submitted from the run page | Submit it from the run page |
| `Could not identify media type`, `Unable to find bookId in` | A file name | Rename the file and upload again |
| `Columns missing in script` | A spreadsheet without a needed column | Correct the spreadsheet. The browser checks spreadsheets only by name |
| `No text files found` | The text path matches nothing | Check the folder and the file extension |
| `There is no trained ... model for ...` | The run needs a model that does not exist | Choose another in *Use model*, or a template that trains |
| `connection timed out`, `connection reset` | Network trouble | Run it again |
| `No space left on device` | The machine's disk is too small | For pods, raise `disk_gb` in `operator.yaml`, commit, and run `article config push`. For serverless, `article image set` raises the endpoint's disk to 100 GB; if it already has that, ask a developer |
| `out of memory` | The GPU's memory is full | Check that the usual GPU was used. If so, lower `batch_mb` in the template |
| `Module failed`, `Error reading response from` | A Python program stopped | The real error is above this line. If there is none, the system may have killed it for using too much memory |
| `Num words input to mms_align` | Alignment returned a different number of words | Ask a developer, with the run number |

If the cause was temporary, run it again. The model is not trained again if it was already saved,
unless *Redo training* is ticked. If training is done but a later step failed, see
[Reusing a past run](README_YAML.md#reusing-a-past-run), which can start from the saved database.

### The run disappeared: no result and no email

- **Time limit.** On RunPod, a run is stopped after `timeout_minutes` in `operator.yaml` (1000
  minutes in the example). On Modal the limit is 24 hours.
- **The machine was lost, or the job was cancelled.** The platform's console says so.
- **The image could not start.** The console shows image or registry errors. Check that the tag
  exists and that the Docker Hub login has not expired.

Run it again. If it happens twice, look at the platform's console log while it runs.

### The run is much slower than usual

- Compare the time of each epoch, and the `qa_align timing` figures, with an earlier run. This
  shows whether the GPU (`model`) or the machine's processors and disk (`wait`) are slow.
- Look for `CPU threads: host CPUs 256, available 27, torch threads 128 -> 27`. The last number
  should not be larger than the number available. Images before v0.1.172 do not have this line, and
  can be very slow on machines with many processors.
- An email titled *Long Running Job* is sent only after about nine hours for a run that trains, so
  do not wait for it.
- If nothing explains it, cancel, and run again: another machine often solves it.

### A pod keeps running after its run has ended

A pod deletes itself. If that fails, its log says `the pod was not terminated`, and **it is billed
until someone terminates it** in the RunPod console. First check that its run is on the view page.

### Nobody received the email

The run may still have succeeded; look at the view page. The log has `Email sent`, or the reason
for the failure.

- Look in the junk folder.
- On Cloudflare's free plan, each recipient must be a **verified destination address** in
  Cloudflare, which is separate from the sign-in list.
- `535` means that the mail server refused the login. Check the secrets, and whether the server
  named in the message is the right one: a variable in the shell takes priority over the Keychain.
  See [Arti email through Cloudflare](courier/Arti%20email%20through%20Cloudflare.md).

### A report looks wrong

- **Audio does not play**: open the report from the view page. A downloaded report plays for only
  7 days.
- **A thump at the start of a verse**: usually the end of the word before it, where the reader
  skipped the first words of the verse. It is not a fault.
- **Very many differences everywhere**: look at the validation report. If its error rate (CER) is
  far above that of other languages, the model learned badly. Check that the text really is the text
  that was read, then train again.
- **A few false differences**: expected. A difference is a place to listen, not a confirmed error.
- **An error that a listener found is missing from the report**: serious. Keep the run and tell a
  developer the verse, the run number, and whether the validation report shows that a filter removed
  it.

## 5. Going back to an earlier version

If trouble began with a new image, go back first and investigate afterwards. Earlier images stay on
Docker Hub. The tag that a run used is in its log and request, and the tags a customer had are in
the git history of `arti_config`.

```
article image set vX.Y.Z --customer NAME
```

An older image refuses request fields that it does not know, so a template that uses a newer field
must go back too. To undo a page change, check out the earlier commit of this repository and run
`article workers deploy run` or `article workers deploy view`.

Try every new image on the `dev` customer before moving others to it.

## 6. Expiry dates and upkeep

These stop Arti2 without any change in the code:

- The payment card and balance at Cloudflare, RunPod, Modal and Docker Hub
- The domain registration
- API tokens with an expiry date. To replace one: `article secret set SECRET`, then
  `article secrets push` for the Workers, and `article image set` for the containers

Each month: run `article config check`, look for forgotten pods in the RunPod console, and look at
each provider's bill.

**Keep a private record** of the following in `arti_config`, never in this repository, which is
public. It should hold no passwords:

- each account's owner, its second owner, and how it is paid for
- the domain registrar and renewal date
- the expiry date of each token
- where the secrets are kept, and who else can reach them
- whom to ask for help

Two people should be able to do everything in this guide. Secrets kept in only one person's
Keychain are lost with that computer. Every one of them can be made again, but only by someone who
can sign in to the accounts.

## 7. What not to do

- Do not run `go test ./...`. Some tests write to the real buckets and send real messages.
- Do not change a report's scoring or filters to make a false difference disappear. That can hide
  real errors. [CLAUDE.md](CLAUDE.md) explains this.
- Do not paste secrets into a chat, an email, or an issue.
- Do not change an endpoint by hand in a console. `article image set` sets it back.
- Do not delete models or input files to free space without asking their owner.

## 8. Asking for help

Ask a developer when the same run fails twice for no reason listed here, when a known error is
missing from a report, or when a fix needs a code change. Send:

- the customer, dataset and run number
- the image tag, from the `Run:` line of the log
- the first `ERROR` line, with the lines around it
- what changed since it last worked
- whether another dataset runs correctly on the same image

## 9. Practice

Do these once on the `dev` customer, using only the documents, while someone who knows Arti2 can be
asked. Each question you have to ask is something missing from this guide; add it.

1. Submit a request with a misspelled field, and find the cause from the log.
2. Add a person to the sign-in list, and to the email addresses.
3. Move `dev` to the previous image, run a dataset, and move it back.
4. Build a new image, and install it on `dev`.
5. Replace a secret, and confirm that a run and both pages still work.
6. Run speech to text again from a saved database.
