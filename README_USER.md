# Using Arti2

This guide is for people who use Arti2. Everything is done from two web
pages:

* **The run page**, `https://run.{customer}.{domain}` - upload a recording and its text, and
start a run.
* **The view page**, `https://view.{customer}.{domain}` - see the results of every run, and open
the reports.

`{customer}` is your organization's short name in Arti2, and `{domain}` is Arti2's domain. The
person who administers your organization's Arti2 account will give you both addresses.

How Arti works is described in [README.md](README.md), and the request files that control a run
in [README_YAML.md](README_YAML.md). Neither is needed to use the pages.

## Signing in

Both pages are protected. Before you can sign in, your email address must be added to the list
of trusted addresses by the person who administers your organization's Arti account. Ask them
to add it.

The first time you open a page, you are asked for your email address and sent a one-time code.
Only trusted addresses are accepted. You stay signed in for a while, after which you are asked
again.

## Preparing a dataset

A dataset is one folder on your computer, holding:

* a folder of audio files, MP3 or WAV, one per chapter, named in FCBH's standard way
* a folder of text files, USX or USFM, one per book

The dataset's name comes from its FCBH identifier, such as `N2MGUPNG`, which must appear in the
folder names. The language code is the identifier's third to fifth letters, `mgu` here.

## Starting a run

On the run page:

1. **Drop the dataset's folder** on the page, or choose a dataset that was uploaded before, under
*Or run a dataset already in Input*.
2. **Check the request fields.** Most are filled in for you:
   * *Dataset*, *Username* and *Language ISO* come from the folder and your sign-in. The language
   code can be changed, for example for an oral Bible translation recorded in a different
   language.
   * *Notify OK* and *Notify error* are who is told when the run finishes or fails: email
   addresses, or `ntfy/<topic>` for a push notification, separated by commas. The page remembers
   them for next time.
3. **Choose a template.** A template is a prepared set of steps, such as `QA`, which trains a
model for the language, transcribes the audio, and writes the compare report. Your organization
provides the templates; the settings in them have been tested on many languages.
4. **Choose the model, if needed.** *Use model* is the dataset whose trained model is used. For
a template that trains, it is always the dataset itself. For a template that does not train, you
can name another dataset, such as one in a closely related language. The list offers the
datasets that have a trained model.
5. **Redo training**, when ticked, trains a new model even if the dataset already has one.
Otherwise an existing model is used, which saves several hours.
6. **Check** checks the request, the file names and the text files, and lists any problems at the
top of the page. Nothing is uploaded until there are none.
7. **Upload and run** uploads the folder and starts the run. If the dataset was uploaded before,
the page asks before replacing it.

*Platform* shows where the run is processed, which the template chooses.

A run that trains a model takes about two to three hours; one that uses an existing model takes
much less. You can close the page once the run has started. You are notified when it finishes.

### Checking before the upload

Before anything is uploaded, the page runs in your browser the same checks that Arti would run
when the job starts, so a run doesn't fail hours later over a problem in the files:

* **The request.** Every field is checked, and so is whether the chosen steps fit together, for
example that speech to text has audio to read.
* **The file names.** The book and chapter of every audio file, and the book of every text file,
must be identified from its name. A name that can't be identified is listed.
* **The text files.** Every USX, USFM or SFM file is read in full and divided into verses and
words, exactly as the run would read it. Any file that can't be read is listed, with the reason,
such as the line of a broken USX tag. (Spreadsheets of script lines are checked only by name.)

The problems are listed at the top of the page. *Check* runs the checks on their own, and
*Upload and run* runs them again first: nothing is uploaded while there are problems. A large
recording does not slow this down, because only the audio files' names are checked, not their
contents.

When a request file is run on data already in Input, only the request is checked, because the
files were checked when they were uploaded.

### Running a request file

*Download request* saves the request the page has built. That file can be edited, then dropped
back on the page under *Or run a request file on data already in Input*, to run it on data that
was uploaded before. This is how a past run's results are reused, for example to run speech to
text again with different filters (see [README_YAML.md](README_YAML.md#reusing-a-past-run)).

## Notifications

When a run succeeds, everyone in *Notify OK* receives an email or a push notification. The email
has two links: one opens the compare report, and the other the page of all the run's files. When a
run fails, everyone in *Notify error* receives the error, and the email has a link to the run's
files, which include its log. You may have to sign in to open a link. If a run takes much longer
than expected, the email addresses in *Notify error* are told that it is still running.

## Seeing the results

The view page has three tabs:

* **Output** - one row per dataset and module, with the latest run number. Choose a run number
and click *Details* to see that run.
* **Input** - the datasets that have been uploaded, and their files.
* **Models** - the trained models, by model and dataset.

### A run's details

The details of a run list its files by kind, such as reports, data and database, with its start
time and duration at the top. For each file:

* **Open** opens a report in a new tab, with its audio working.
* **Show** shows a text file, such as the log, on the page.
* **Download** saves the file. A downloaded report keeps playing its audio for 7 days, without
signing in, so it can be sent to a reviewer.

*Notes* holds your own notes about the run; click *Edit* to change them. *Delete* removes the
run, after asking you to confirm.

## The reports

A proofing run produces these reports:

* **The compare report** - the main report. It lists each verse where the transcript differs
from the text, the largest differences first. Red characters are in the text only, and green
characters in the transcript only.
  * *Play* plays the verse. While it plays, the text is highlighted as it is heard, by character
  or by word. *Highlight* chooses Character, Word or Off. Clicking any character plays from that
  point, even with the highlight off.
  * *Speed* slows the audio to 0.75 or 0.5, to make a difference easier to hear.
  * *Hide Headings* hides the book and chapter headings, which are often not read.
  * *Show Uroman* shows the text in Latin letters, for a reviewer who cannot read the script.
  * The table can be sorted by column, and searched.
* **The validation report** - how well the model learned the language, epoch by epoch, and what
each filter removed from the comparison and why.
* **Timestamp files** - the time of every verse, word and character, as CSV and JSON files.

Each difference in the compare report is a place to listen, not a confirmed error. The reviewer
listens to each one and decides whether the reader made a mistake. Arti has already removed the
differences most likely caused by speech to text rather than by the reader (see
[Filters](README.md#filters)).

## When something goes wrong

* **The page lists problems after *Check*.** Each says which file or field is wrong, such as a
file name that does not follow FCBH's naming, or a USX file that cannot be read. Correct the
files and drop the folder again.
* **The run failed.** The *Notify error* email has the error, and a link to the run's details on the
view page, which show its status and log.
* **A report's audio does not play.** Open the report from the view page, rather than from a
saved copy older than 7 days, or download it again.
* **Anything else.** The person who supports Arti2 has a guide for it,
[README_SUPPORT.md](README_SUPPORT.md). Tell them the dataset, the run number, and when you
started the run.
