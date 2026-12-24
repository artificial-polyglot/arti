# Artificial Polyglot (Arti)

[![Ask DeepWiki](https://img.shields.io/badge/DeepWiki-Ask-blue)](https://deepwiki.com/artificial-polyglot/arti)
[![Go Reference](https://pkg.go.dev/badge/github.com/artificial-polyglot/arti.svg)](https://pkg.go.dev/github.com/artificial-polyglot/arti)

AI proofing of audio Bibles against their text, for languages that no speech model has learned.

## Objective

Artificial Polyglot, nicknamed Arti, is open source software that checks audio Bibles by using
AI to compare each recording with the text that was recorded. The languages it serves have
usually just been translated, so no existing speech model knows them. Arti therefore trains a
model for each language from the recording itself. It then lists every place where the reading
appears to differ from the text, such as a missing, added or misread word, and a reviewer
confirms each one by listening.

Developed for Faith Comes by Hearing, Arti has reduced the time required to proof an audio
New Testament from 10-15 days to 2-3 hours. It is used to check audio Bibles recorded in the
field. Its forced alignment has also been used to update the verse timestamps of 2000 Bibles
in Bible Brain.

Arti was developed pro bono, and is MIT-licensed.

## Setup

To use Arti from its web pages, see [Using Arti](README_USER.md).

To install Arti with your own accounts, see [Setting up arti from scratch](README_SETUP.md).

To help users when something goes wrong, see [Supporting Arti2](README_SUPPORT.md).

## Features

* Read Text - USX, USFM, Excel script, and CSV files, or text downloaded from Bible Brain.
Text that is not recorded, such as footnotes and cross references, is removed automatically.
* Read Audio - MP3 and WAV files, or audio downloaded from Bible Brain, organized as chapter
files or script line files.
* Verse Delineation - Forced alignment gives timestamps for every verse, word and character
(see Audio Delineation).
* Model Training - Trains a speech recognition model for each language from its own audio and
text. Verses that forced alignment found likely to contain errors are left out, so that the
model does not learn them (see Training).
* Speech to Text - Transcribes each verse with the trained model, and aligns the text to the
same audio. A dataset can also use the model of a closely related language.
* Filters - Remove differences most likely caused by speech to text rather than by the reader:
spacing, spelling variants, verse boundary errors, hallucinated words, and words the model
did not hear (see Filters).
* Compare Report - A character-level comparison of text and transcript, with an audio player,
karaoke highlighting, click-to-play and slower playback, so reviewers can confirm each error
by ear (see Comparison).
* Other Reports - A validation report of training and filter results, and timestamp data for
characters, words and verses.
* Web Submission - Runs are started from a web page by dragging in the files and choosing a
template, and run on serverless GPUs.
* Output Delivery - Every run's request, log, database and reports are saved, shown on a web
page, and announced by email, push notification, or a message queue (see Courier).

### Input Formats Supported

Text and audio can be uploaded, or downloaded from Bible Brain.

**Text:**
* USX - Unified Scripture XML
* USFM - Unified Standard Format Markers, also called SFM
* XLSX, XLSM - Excel audio scripts, one row per script line
* CSV - Arti's own text format
* Bible Brain - USX or plain text

When files are submitted from the web page, USX and USFM files are checked in the browser,
and any errors are shown before the run is started.

**Audio:**
* MP3 - MPEG-1 Audio Layer III
* WAV - Waveform Audio File
* Bible Brain - MP3

Audio can be chapter files or script line files (see Audio Granularity).

### Data Cleaning

An Excel script contains exactly the text that is recorded. USX and USFM files also contain
text that is not read aloud, such as introductions, section headings, footnotes and cross
references. Arti removes all of this as it reads the file, so that the text contains only what
is read. No manual cleaning of the files is needed.

Each USFM marker is either kept or removed. Scripture paragraphs, poetry and lists are kept;
introductions, headings, notes, cross references, and published chapter and verse numbers are
removed. A marker Arti does not know is removed, and noted in the run's log.

Arti also adds the lines a narrator announces: the book's title, and a heading with the chapter
number at the start of each chapter. These are numbered verse 0, and the compare report hides
them by default.

### Script Versification

A script is organized by script line, not by verse, so that each line holds the text of one
speaker, as it is recorded. The other text formats are organized by verse. Arti can read a
script either way. With `detail: verses` in the request, the script lines of each chapter are
joined and split again at the verse numbers that scripts carry in the text, written `{n}`. A
verse bridge such as `{3}-{4}` becomes verse 3-4, and the text before the first verse number,
the book title and chapter heading, becomes verse 0.

Reading a script by verse lets it be used like USX or USFM, for example to compute verse
timestamps or to write reports by verse, while its text still matches the recording exactly.

### Audio Granularity

Audio files are recorded as script lines, and then later the script lines are 
combined into chapter files.  Arti is able to process audio script lines 
and audio chapter files.

## Audio Delineation

Forced alignment finds where each verse, word and character of the text is spoken in the audio.
The request's `timestamps` section chooses one method:

* `mms_align` - The standard method. It uses Meta's base MMS model, trained on over 1,000
languages, through the forced alignment built into torchaudio. The text is first romanized with
uroman, so text in any script can be aligned without a trained model. Each chapter's text is
aligned as a whole, giving a time and a score to every character, word and verse. The scores
show how well the audio matches the text, and are used to keep likely errors out of training
and by the missing words filter.
* `chapter_align` - Alignment with a trained model, the dataset's own or, through `use_model`,
that of a closely related language. The chapter's audio is processed in overlapping 20 second
windows. It gives verse times only, so it cannot prepare a dataset for training. It is meant
for audio that cannot be aligned with its own text by the base model, such as oral Bible
translations.
* `bible_brain` - Uses the timestamps already published in Bible Brain.
* `mms_fa_verse` - The original forced alignment scripts of the MMS project (Fairseq). It is
obsolete, but is kept for comparing the accuracy of the methods.

### Character Level Timestamps

Forced alignment with `mms_align`, and with the trained model in speech to text, gives a
timestamp for each character of the text. Verse delineation is often thought of as two numbers,
a beginning and an ending time, but this is an oversimplification. The timestamps that best
synchronize an audio player to the text are not the best timestamps for training a model.

With character timestamps, Arti can place a verse boundary wherever it is needed. For playing,
each verse runs from the midpoint of the pause before it to the midpoint of the pause after it,
so no audio between verses is left out. For training, each sample is cut a fixed padding before
its first word and after its last, limited to half the pause to the neighbouring verse, so that
the model hears the whole verse and little of its neighbours.

## Training

The languages Arti proofs have usually just been translated, so almost none of them are among
the languages any existing speech model was trained on. Arti therefore trains a model for each
dataset, from that dataset's own audio and text. The pretrained model is a starting point that
already knows how to hear speech. Training teaches it the sounds and spelling of the new language.

The model is a wav2vec2 model with a CTC output layer, whose vocabulary is the characters of the
dataset's text. The request's `model_base` chooses the starting point:

* A pretrained encoder, such as Meta's `facebook/mms-1b` or `facebook/mms-300m`. The whole
model is trained, except the convolutional layers that read the raw audio.
* `facebook/mms-1b-all` with an MMS adapter. The base model is frozen, and only a small
added set of weights, the adapter, is trained.
* `wav2vec2ctc` - a model trained from nothing, to see how much pretraining helps a model
that only needs to learn one language.

About a dozen base models were tested and compared, and only a few gave excellent results.
`facebook/mms-1b` is the one Arti uses by default.

The request's `sample_type` chooses what each training sample is: a verse, a phrase (the
words between punctuation marks), or a word. Samples are cut from the audio at their forced
alignment timestamps.

### Keeping errors out of training

A model trained on a recording that contains mistakes would learn the mistakes, and would no
longer report them. So before training, Arti removes the samples most likely to contain
an error:

* The samples whose weakest word has the lowest forced alignment score. `fa_prune_pct` sets
the percentage removed. A percentage is used rather than a fixed score, because scores vary
widely from one language to another.
* The 400 samples with the longest pauses between words, which often mark a word that was
skipped or a passage that was reread.
* Headings, which are often not read.

### Validation and choosing the model

The removed samples become the validation set, so they are still useful. After each epoch
they are transcribed, and their character error rate (CER) is measured. 500 verses that were
used in training are also transcribed, cut into pieces in the same way as in Speech to Text.

Training runs for `num_epochs`. The learning rate rises during a short warmup, then falls
linearly to zero at the last epoch. The model is saved after each epoch. The epoch that is
published is the one with the lowest CER on those 500 verses, because that is how speech to
text will use the model. If the model is still producing empty transcripts after 4000 updates,
training fails instead of publishing a useless model.

Each epoch's loss and validation CER are saved in `training_info.json` beside the model, and
are shown in the validation report. The model is stored in the Models bucket under its model
base and dataset name. A dataset that already has a model is not trained again, unless
`redo_training` is set.

## Speech to Text

Arti's speech to text step, qa_align, uses the model trained for the dataset (see Training)
to transcribe each verse. In the same pass, it aligns the verse's text to the audio.

The verse timestamps from forced alignment divide each chapter's audio into verse clips.
These are read directly from the chapter's WAV file at those exact times. With
`qa_align_phrases`, each verse is instead cut into pieces at its phrases. These are the same
phrases used in training, so a model trained on phrases is not asked to hear a whole verse at
once, which sometimes causes it to drop a phrase. The pieces still cover all of the verse's
audio. A pause of less than a second between two phrases is split between them. A longer
pause becomes a piece of its own with no text, so anything spoken in it shows up as an addition.

The clips of a chapter are run through the model in batches, sorted by length. For each clip
the model produces:

* Transcript - the most likely character in each 20 ms frame of audio (greedy decoding).
  No language model or beam search is used, because these pull the transcript toward the
  expected text and would hide real reading errors.
* Transcript timestamps - the time of each transcribed character, so that the compare
  report can highlight the text as the audio plays.
* Forced alignment - the original text aligned to the same model output. This gives each
  character of the text a time, and a score of how well the audio supports it. A low score
  points to a likely error, even where the transcript matches.

The results are stored by character, word and verse in the run's database, in the
`*_qa_align` tables, where the Comparison step reads them.

Normally a dataset is transcribed with its own model. A request's `use_model` can name
another dataset's model instead, such as one trained on a closely related language.

## Filters

A transcript differs from the text for two reasons: the reader made an error, or speech to text
did. Only the first kind matters to a reviewer, so the filters look for differences that speech
to text most likely caused, and remove them before the compare report is written.

Each filter is turned on in the request's `stt_filters` section, and they run in the order
below. They change only the copy of the transcript used for the reports. The database keeps
what the models produced. When filters are on, a filter report is also written. It shows every
change each filter made and why, and the number of differences left after each filter.

### Spaces and hyphens (`space_hyphen`)

Speech to text often joins two words, splits one word in two, or writes a hyphen as a space or
leaves it out. Where part of the transcript differs from the text only in its spaces and
hyphens, it is given the text's version. This runs first, so that the other filters compare the
same words.

### Alignment boundaries (`fa_boundary`)

When forced alignment puts the boundary between two verses too early, the end of one verse is
heard in the next verse's audio. The first verse's transcript is missing its last letters, and
the next verse's transcript begins with them. A boundary that is too late does the opposite.
When the letters missing from one verse are exactly the extra letters in the other, the letters
are moved back to their own verse, and the play boundary between the two verses is moved by the
time those letters take to read. A match on both sides is required, because that is what tells
a boundary error apart from a reader who really repeated or left out words.

### Character pairs (`char_pairs`)

Speech to text often writes one character for another that sounds the same, and in some
languages the spelling itself varies. Across the whole dataset, the filter counts how often each
character of the text is written as each other character. A pair that replaces more than 5% of
a character's occurrences is treated as a spelling difference, not an error, and is changed back
to the text's character. Three kinds of difference are changed back however often they occur:

* A letter written with or without a diacritic, such as é for e.
* Vowels listed as equivalent, such as the long and short i of the Bengali script. Each pair
should be confirmed by someone who knows the script.
* A single added or missing character that can be ignored, such as the Bengali virama.

### Hallucinations (`hallucinations`)

A trained model sometimes writes whole words that were never spoken. If a reader really did
say extra words, forced alignment had to fit the text around them, so that part of the text
takes longer to read than expected. The filter measures this spare time, both near the added
words and across the whole verse. Added words are kept when there is time for at least half of
them, and when that is more spare time than 90% of the verses in the dataset have. Otherwise they
are removed. Added words that are really a word of the text read in another order, or misspelled,
are kept. So are additions of fewer than 3 letters, which are not judged.

### Missing words (`missing_words`)

A word of the text can be missing from the transcript because the reader left it out, or
because the trained model did not hear it. The trained model cannot tell these apart, because
it made the transcript. So the filter uses the forced alignment done earlier by a different
model, the base MMS model, on the same audio. When a word really is missing from the audio, that
model has nowhere to put it, and gives it a score near 0. A word scoring 0.2 or less is confirmed
as missing, and stays in the report as a reading error. A word with a higher score was most
likely spoken, so it is put back into the transcript. Only whole missing words are checked, and
words containing digits are skipped, because neither model can align digits that the reader says
as words.



## Comparison

After the filters, each verse's text is compared character by character with its transcript.
Every verse with a difference is listed in the compare report, an HTML page that a reviewer
works through in a browser, deciding each difference by listening to the audio.

### The compare report

Each row is one verse: its line number, the length of its largest difference, a Play button,
its reference, and the text comparison. Characters shown in red are in the text only, and
characters in green are in the transcript only. A row is listed when one of its differences is
longer than 2 characters. This keeps single-letter spelling variations out of the report. Rows
are first sorted by the length of their largest difference, so the most likely reading errors
come first. Sorting on the line number, the first column, puts the rows back in Bible order, so
the report can be read straight through, book by book and chapter by chapter. The table can also
be searched.
At the end, the report gives the total characters added and missing, and the number of verses
listed.

The report's controls:

* **Play** plays just that verse from the chapter's audio.
* **Speed** plays the audio at normal speed, 0.75 or 0.5 speed, to make a difference easier to hear.
* **Highlight** chooses karaoke by Character (the default) or by Word, or turns it Off (see
below). With it off, clicking a character still plays from that point.
* **Hide Headings** hides section headings, which are often not read. It is on by default.
* **Show Uroman** shows the text and transcript transliterated into Latin letters with uroman,
for a reviewer who cannot read the language's own script.

### Karaoke

While a verse plays, the text comparison is highlighted as it is heard, one character or one word
at a time. The timestamps are computed specifically for the transcript. While speech to text
decodes each verse, it records the audio frames from which each character of the transcript was
taken, and so the moment that character was heard. Timestamps from the forced alignment of the
text could not be used here: they belong to the text, not to what was heard, so they have no time
for words that the reader added, and they give a time even to words that the reader left out.
Because the highlighted characters are the ones actually heard, the highlight stays in step with
the audio, even where the reading differs from the text. Characters added by the filters are
given times between their neighbours.
Text that is missing from the audio has no time of its own, so it is outlined as skipped when the
highlight passes it. This shows the reviewer exactly where in the audio a difference is, and makes
an omission easy to hear.

Clicking any character plays the verse from that point (from the start of the word in word mode).
Clicking text that is missing plays from just after it.

### Other outputs

* The same comparison is saved as JSON (`_Pairs.json`), for anyone who wants to build their own
report.
* When filters are on, the filter report shows what each filter changed (see Filters).

Earlier versions of Arti required the audio files to be on the reviewer's own computer. Arti now
plays the audio directly from the input bucket on R2 or S3, through signed links in the report.
For security, a signed link expires: a report downloaded to the reviewer's computer plays its
audio for 7 days. Downloading the report again from the view page gives it fresh links. 7 days
is the longest a signed link can last; it can be shortened if needed.

### How text is matched

Arti matches text in several places, and uses the method that suits each one:

* **The report's comparison** uses diff-match-patch (Myers' diff algorithm), with a cleanup that
moves differences to word boundaries, so that they are easy for a person to read.
* **Error counts** (the character error rate in validation and the counts in the filter report)
use a Levenshtein alignment, where a changed character counts as one substitution, not as one
deletion and one addition.
* **Speech to text** maps the forced alignment's characters back to the words of the text with
Myers' diff.
* **The hallucination filter** matches whole words, using their longest common subsequence.
* **The alignment boundaries filter** compares the letters at the end of one verse with the
letters at the start of the next.
* **Karaoke** matches the transcript as speech to text produced it with the transcript after the
filters, so that every character shown keeps the time at which it was heard.

## Courier

Courier delivers the results of every run, whether the run succeeded or failed.

### Saving each run

At the end of a run, Courier saves everything the run used and produced to the Output bucket:

* the request file
* the log
* the run's SQLite database
* every report and data file the run produced
* its start time, its duration, and the error if it failed

Each run is stored under `username/dataset/component/run/`, where run is a five-digit number
one higher than the dataset's last run, so no run ever overwrites another. The run's view page
lists these files, so a reviewer can open the reports in a browser.

A newly trained model is saved to the Models bucket in the same way as soon as training ends,
under its model base and dataset name with the next run number. Later steps of the same run, and
later runs, use the latest model.

### Notifications

The request's `notify_ok` and `notify_err` lists say who is told when a run succeeds or fails.
Each entry can be:

* an email address. The email links to the compare report and to the page of all the run's
files, where the reader signs in; a failure email also has the error.
* `ntfy/<topic>`, a push notification through ntfy.
* `sqs/<queue>`, a JSON message on an Amazon SQS queue, for a system that submits jobs to Arti
automatically.

If a run takes much longer than expected for the steps it was asked to do, the email addresses in
`notify_err` are told that it is still running.

## Processing

Arti is made of modules, each doing one task: reading USX, reading a script, forced alignment,
training, speech to text, a report, and so on. A run does only the modules its request file asks
for. For example, one request may read the text and audio and compute timestamps, while another
trains a model, transcribes the audio and writes the compare report. Request files are described
in [README_YAML.md](README_YAML.md).

Every module reads its input from the run's SQLite database, and writes its output to the same
database. The database is created at the start of the run, and holds the text, words, characters,
timestamps, scores, transcripts and filter results, along with the request itself. Because the
database is saved after every run (see Courier), it is a complete record of how each result was
reached, and an excellent resource for investigating problems or extracting additional data.
A later run can also start from a saved database. Its request then leaves out the modules whose
results the database already holds, for example, to rerun speech to text and the reports without
reading the text and aligning the audio again.

People submit a run through a web page. They drag the text and audio files into the page and
choose a request template, such as training and proofing. The page builds the request file from
the template, checks it, uploads the files, and starts the run. A system that submits jobs
automatically writes the request file itself.

Forced alignment of a New Testament and speech to text take about 15 minutes each, and training
takes several hours, so Arti does not answer requests directly. Each run is a job, started on a
GPU server, which delivers its results through Courier when it finishes. Using this, a batch of
verse delineation jobs was run to update the timestamps in Bible Brain for 2000 Bibles.

## Architecture

Arti is a single Go program with a central controller. The controller has a prescribed sequence of
steps: read the text, read the audio, compute timestamps, train, run speech to text, compare, and
write the output. At each step it runs the module that the request chooses, or skips the step if
the request asks for none. The request chooses which modules run, but not their order.
For example, reading text is done by four separate modules: parse_usx, parse_usfm, read_script
and read_csv. The AI components, such as training and speech to text,
are written in Python. A Go module starts its Python program once, and exchanges data with it
through its standard input and output, so the model is loaded only once for a whole run.

All modules read and write through one SQLite schema, and each run has its own database
conforming to it. A module depends only on the database, not on the other modules, so new
modules are straightforward to add, and a module can be rewritten without affecting the rest.

Several modules, those in the `cmd` folder that have a `main` folder, can also be run as
standalone programs: mms_align, wav2vec2 training, qa_align, compare_rpt, proofing_rpt and
timestamp_rpt. Each takes a request file, opens its database, runs, and saves its results through
Courier, so a single step can be run or tested by itself.

Arti runs in a Docker container on serverless GPUs, at RunPod or Modal. The web pages that
start runs and show their results are Cloudflare Workers, protected by Cloudflare Access. Input
files, results and trained models are kept in Cloudflare R2 buckets. `article`, Arti's command
line executive, configures and deploys all of this ([README_CLE.md](README_CLE.md)).
