# Request Files

Every Arti run is described by one request file, written in YAML. Arti is a pipeline of
steps, always run in the same order. The request says which steps to run, which method to use
for a step that has more than one, and whether to start from the results of a past run.

The steps, in order:

1. [Identify the dataset](#1-identify-the-dataset)
2. [Read the text](#2-read-the-text)
3. [Read the audio](#3-read-the-audio)
4. [Timestamps](#4-timestamps)
5. [Training](#5-training)
6. [Speech to text](#6-speech-to-text)
7. [Filters](#7-filters)
8. [Reports](#8-reports)
9. [Notification](#9-notification)

A step the request does not mention is skipped. [Reusing a past run](#reusing-a-past-run)
explains how to start from a saved database, and [Older options](#older-options) lists options
kept for comparison and testing.

## Templates and the run page

On the run page, a request is built from two parts:

* **The template** chooses the steps and their settings. Templates are YAML files in the
`templates` folder of the Models bucket, and are chosen from a list on the page.
* **The page** fills in the identifying fields: the dataset name, username, language, email
addresses, and the locations of the uploaded text and audio.

So a template contains only the steps. This is the QA template, which trains a model, runs
speech to text and the filters, and writes the compare report and timestamp files:

```yaml
is_new: true
timestamps:
    mms_align: true
training2:
    redo_training: false
    model_base: facebook/mms-1b
    sample_type: phrase
    fa_prune_pct: 5.5
    batch_mb: 4
    num_epochs: 32
    learning_rate: 7E-05
    warmup_pct: 5
    grad_norm_max: 0.4
    min_audio_sec: 0.5
    use_bf16: true
    logging_steps: 10
speech_to_text:
    qa_align: true
    qa_align_phrases: true
stt_filters:
    space_hyphen: true
    fa_boundary: true
    char_pairs: true
    hallucinations: true
    missing_words: true
output:
    compare_report: true
    timestamp_data: true
run:
    platform: runpod_pod
```

A request file can also be downloaded from the run page, edited, and dropped back on the page.

Request files are checked strictly: a misspelled or unknown field is an error, not ignored.
`true` and `yes` are both accepted. Tabs are not allowed in YAML; indent with spaces.

## 1. Identify the dataset

```yaml
is_new: true                 # true for a new dataset; false to start from a saved database
dataset_name: N2SKNBSP       # the dataset's name; spaces become underscores
username: GaryNTest          # the top folder of the dataset's results in the Output bucket
language_iso: skn            # ISO 639-3 code of the language
bible_id: SKNBSP             # alternative to language_iso, for Bible Brain data
testament:                   # optional; without it, every book given is processed
    nt: true
    nt_books: [MAT, MRK]     # or only these books
    ot: true
    ot_books: [GEN]
```

`dataset_name`, `username`, and either `language_iso` or `bible_id` are required. The run
page fills these in.

Two optional fields concern the model:

* `use_model` - use the model trained for another dataset, such as one in a closely related
language, instead of this dataset's own. It cannot be used in a request that trains.
* `alt_language` - the language code to give the base MMS model in forced alignment, when it
should differ from `language_iso`.

`run.platform` says where the run page sends the request: `runpod`, `runpod_pod` or `modal`.
The template gives it. When the run is submitted, the run page adds the rest of the `run`
section, recording who submitted it, when, and with which image. That record changes nothing
about the run.

## 2. Read the text

```yaml
text_data:
    aws_s3: s3://Input/N2SKNBSP/text/*.usx
```

Give one source:

| Field | Source |
|---|---|
| `aws_s3` | Files in a bucket. Name the bucket as `Input`, `Output` or `Models`, never by its real name. The run page fills this in for the files it uploads. |
| `bible_brain` | Download from Bible Brain: `text_usx_edit`, `text_plain_edit` or `text_plain`. Needs `bible_id`. |
| `file` | Files on the machine running Arti, for local testing. |

Without `text_data`, no text is read. The file types and the cleaning of USX and USFM are
described in [README.md](README.md#input-formats-supported).

A script can be read by script line, or by verse:

```yaml
detail:
    verses: true             # the default: verses
    lines: true              # or: script lines
```

## 3. Read the audio

```yaml
audio_data:
    aws_s3: s3://Input/N2SKNBSP/audio/*.mp3
```

The sources are the same as for text: `aws_s3`, `file`, or `bible_brain` with one of
`mp3_64`, `mp3_16` or `opus`. For Bible Brain, `set_type_code: audio` prefers a recording without
background music, and `audio_drama` one with it. Without `audio_data`, no audio is read.

## 4. Timestamps

Forced alignment finds where each verse, word and character is spoken. Choose one method:

```yaml
timestamps:
    mms_align: true
```

| Method | Use |
|---|---|
| `mms_align` | The standard method: the base MMS model, with times and scores for every character, word and verse. Needed before training. |
| `chapter_align` | Aligns whole chapters with a trained model (`training2.model_base`, and `use_model` for another dataset's model). Verse times only. For audio, such as oral Bible translation, that the base model cannot align with its text. |
| `bible_brain` | Uses the timestamps published in Bible Brain. |

Timestamps need both text and audio. The methods are described in
[README.md](README.md#audio-delineation).

## 5. Training

Trains a speech recognition model for the dataset. Training runs when `num_epochs` is given:

```yaml
training2:
    redo_training: true
    model_base: facebook/mms-1b
    sample_type: phrase
    fa_prune_pct: 5.5
    num_epochs: 32
    ...
```

| Field | Meaning |
|---|---|
| `model_base` | The pretrained model to start from, such as `facebook/mms-1b` or `facebook/mms-300m`. |
| `sample_type` | What one training sample is: `verse`, `phrase` or `word`. |
| `fa_prune_pct` | The percentage of samples with the lowest forced alignment scores to leave out of training, as likely errors. |
| `num_epochs` | The most epochs to train. |
| `redo_training` | Train again even if the dataset already has a model. Otherwise an existing model is used. |
| `batch_mb`, `grad_accum` | Batch size in megabytes of audio, and the batches added together before each update. |
| `learning_rate`, `warmup_pct`, `grad_norm_max` | The learning rate, the percentage of training over which it warms up, and the gradient clipping limit. |
| `min_audio_sec`, `use_bf16`, `logging_steps` | The shortest sample, whether to compute in bfloat16 on CUDA, and how often to log. |

All fields except `redo_training` and `grad_accum` are required when training. Training needs
timestamps from `mms_align`, in this run or in the saved database. How training works is
described in [README.md](README.md#training).

The settings in the current templates are the result of extensive testing on many languages.
Keep them unless you are testing a change.

## 6. Speech to text

```yaml
speech_to_text:
    qa_align: true
    qa_align_phrases: true
```

`qa_align` transcribes each verse with the trained model, and aligns the text to the same audio.
With `qa_align_phrases`, each verse is transcribed in pieces cut at its phrases, which avoids
dropped phrases with a model trained on phrases. It needs the phrases that training with
`sample_type: phrase` records, in this run or in the saved database. Speech to text
needs audio, and a trained model: from this run, from a past run, or named by `use_model`.

After speech to text, a validation report of the training is written automatically.

## 7. Filters

The filters remove differences most likely caused by speech to text rather than by the reader.
Each is turned on separately, and they run in this order:

```yaml
stt_filters:
    space_hyphen: true       # spaces and hyphens
    fa_boundary: true        # verse boundaries placed wrongly by forced alignment
    char_pairs: true         # characters commonly written for one another
    hallucinations: true     # added words the audio has no time for
    missing_words: true      # missing words the base model found in the audio
```

When any filter is on, a filter report is also written. The filters are described in
[README.md](README.md#filters).

## 8. Reports

```yaml
output:
    compare_report: true
    proofing_report: true
    timestamp_data: true
```

| Report | Contents |
|---|---|
| `compare_report` | The text compared with the transcript, with an audio player and karaoke highlighting ([README.md](README.md#comparison)). |
| `proofing_report` | Words likely to be wrong in the audio, from the forced alignment scores and pauses. |
| `timestamp_data` | Timestamps of every verse, word and character, as CSV files and one JSON file. |

`compare_report` and `proofing_report` need the results of `qa_align`, from this run or from a
saved database.

## 9. Notification

```yaml
notify_ok: [someone@example.org]
notify_err: [someone@example.org, ntfy/arti-errors]
```

`notify_ok` is told when a run succeeds, with the reports attached, and `notify_err` when it
fails, with the error and the log. An entry is an email address, `ntfy/<topic>` for a push
notification, or `sqs/<queue>` for a message on an Amazon SQS queue. The run page fills these in.

Every run's request, log, database and reports are saved in the Output bucket whatever the
request says (see [Courier](README.md#courier)).

## Reusing a past run

Every run saves its SQLite database, which holds the results of every step. A new run can start
from it and do only the steps that are still needed, such as running speech to text again with
different filters, without reading the text and aligning the audio again:

```yaml
is_new: false
database:
    aws_s3: s3://Output/GaryNTest/N2SKNBSP/arti/00003/database/N2SKNBSP.db
audio_data:
    aws_s3: s3://Input/N2SKNBSP/audio/*.mp3
speech_to_text:
    qa_align: true
stt_filters:
    hallucinations: true
output:
    compare_report: true
```

With `is_new: false`, `database` is required. The request leaves out the steps whose results
the database already holds, here the text, timestamps and training. The audio is given again,
because speech to text reads the audio files themselves.

A trained model is reused in the same way without any setting: a run uses the dataset's
existing model unless it trains a new one, or `redo_training` is set.

## Older options

These options are still accepted, but are kept only for comparing methods or for testing. They
are not used in current templates.

| Option | What it is |
|---|---|
| `timestamps: mms_fa_verse` | The original MMS forced alignment scripts (Fairseq). |
| `training: mms_adapter` | Training an MMS adapter, replaced by `training2`. |
| `speech_to_text: mms_asr`, `adapter_asr` | Speech to text with the base MMS model, or with an MMS adapter. |
| `stt_decoder` | Decoders for `mms_asr` and `adapter_asr`. `qa_align` always uses greedy decoding. |
| `compare` | The original comparison of two datasets' text, with its normalization settings. Not used with `qa_align`. |
| `output: csv`, `json`, `sqlite` | Older data files. The database is always saved. |
| `sheet_columns` | Column numbers for a spreadsheet script with a nonstandard layout. Experimental. |
| `text_data: post`, `audio_data: post` | Files sent to the original Arti server in the request. |
| `database: file` | A database file on the machine running Arti, for local testing. |
| `priority` | Not used. |
