# Spec: whole-chapter qa_align and OBT alignment

Status: first draft, 2026-12-05.  Not reviewed.

## 1. Purpose

An oral Bible translation (OBT) is recorded audio in a language that has no text.  Often a
closely related language does have a written Bible.  arti can train an adapter on that related
language and then transcribe the OBT audio with it.  The transcript is written in the related
language's orthography, which is intended.

This spec adds two things:

1. **Whole-chapter qa_align.**  Speech to text over a whole chapter at once, giving a time for
   every character of the audio, without first needing verse timestamps from forced alignment.
2. **OBT alignment.**  An alignment of the related language's text to that transcript.  It is used
   for two things:
   - **Review:** pointing to places in the OBT that someone should listen to.
   - **Verse timing:** where each verse starts and ends in the OBT audio.

Both texts use the same orthography, so no uroman or phonetic step is needed.  (Uroman would only
be needed if the source text were in another script or another language, see section 9.)

## 2. Why the current qa_align can't do this

qa_align today (`cmd/speech_to_text/qa_align`) works one verse at a time.  It takes each verse's
begin and end time from the forced alignment step (`SelectFAScriptTimestamps`), transcribes that
clip, then force-aligns the verse's text to the clip.

For an OBT that falls apart:

- Forced alignment assumes the audio says the text.  An OBT is a translation, so the verse times
  it produces are unreliable, and every later step inherits the error.
- Force-aligning the related language's text to each clip assumes the same thing.

Whole-chapter transcription needs no verse times, so it removes both problems.  It may also help
ordinary QA, where a reading error near a verse boundary can throw off the verse times (section 8,
phase 2).

## 3. The earlier attempt: `legacy/mms/asr_align`

Started in 2025, last touched 2026-10-15, never finished.  What it did:

- `asr_align.py` transcribes a whole chapter in one pass and returns each character with one time.
- `asr_align.go` diffs the transcript with the chapter text (diffmatchpatch), copies the times onto
  the text's characters, and writes word and verse times into the `words` and `scripts` tables.

Why it stalled, and what this spec does instead:

| Problem in asr_align | This spec |
|---|---|
| The whole chapter goes into the model in one pass.  Long chapters run out of GPU memory, and on the Mac anything over about 20 s. | Fixed-length windows with overlap (section 4.1). |
| A separate Python script that duplicates model loading. | A chapter mode in `qa_align.py`, which already loads every model type and batches. |
| Only an end time per char, and no score. | Begin, end and score per char, as `transcript_chars_qa_align` has now. |
| Overwrites the times in `words` and `scripts`, which forced alignment owns. | Writes to its own tables (section 6). |
| Characters heard but not in the text had no clear home (README items 1–3). | For OBT they stay in the transcript, and the alignment only maps verse boundaries (section 5.3). |
| Plain diff, insert and delete only. | Anchors first, then character alignment between them (section 5.2). |

When this work is done, delete `legacy/mms/asr_align`, the `mms_asr_align` request field (already marked
"to be deleted") and its branch in `controller.go`.

## 4. Whole-chapter qa_align

### 4.1 Emissions for a whole chapter

wav2vec2 / MMS attention grows with the square of the clip length, so a chapter can't go in as one
clip.  Use the method the Hugging Face ASR pipeline uses for long audio:

1. Cut the chapter's 16 kHz audio into windows of `W` seconds, each overlapping the next by `S`
   seconds on each side.  Starting values: `W = 20`, `S = 2`.
2. Run the windows through the model in batches.  The windows are all the same length, so they
   batch with no padding, apart from the last one.
3. From each window keep only the frames of its middle part (drop `S` seconds at each inner edge),
   and concatenate.  The result is one chapter-long matrix of log probabilities, at 20 ms a frame,
   with no frames lost or repeated.

Windows don't need to be cut at pauses, because the dropped edges hide the cut (true for the
forced alignment; see 4.4 for what long windows do to the transcript).  `W = 20` also
keeps every window inside the Mac MPS limit, so `filterLongClips` isn't needed in chapter mode.

### 4.2 Transcript characters

Greedy decoding of the chapter matrix gives the transcript and, for every character, its begin
time, end time and score.  This is the existing `transcriptChars` function in `qa_align.py`,
applied to the chapter matrix instead of a verse clip.  Times are chapter times.

These characters are in the trained language's own orthography, not uroman.  The adapter's
vocabulary is built from the training text after `normalizeText` (lower case and NFC), so its output is that same normalised orthography, as in `transcript_chars_qa_align`
today.  Nothing in this spec reads the `chars` table, which holds uroman characters from the base
MMS forced alignment (`mms_align`), with `words` taking its times from the first and last of them.

No beam search or language model, as now.

### 4.3 Forced alignment of the chapter text (ordinary QA only)

When the audio is a reading of the text, the chapter's text can be force-aligned to the chapter
matrix in one call to `torchaudio.functional.forced_align`.  That gives every text character a
time without verse timestamps from the earlier forced alignment.  The results go into the same
`chars_qa_align`, `words_qa_align` and `scripts_qa_align` rows that verse mode writes, so the
filters, validation and reports work unchanged.  The scoring stays as it is.

This step is skipped for OBT, because there the text is not what was said.

Risk: forced alignment memory grows with frames × characters.  A long chapter (Psalm 119, about
25 minutes) may need to be split at confident anchors first.

### 4.4 What was built: timestamps chapter_align

The first build (December 2026) did 4.1–4.3 as `speech_to_text: chapter_align`, filling the
qa_align tables.  The forced alignment was good: on P2LBEBTI and N1SKNSEC its verse times came
within about 0.1 s of verse-mode qa_align.  The greedy transcript of 4.2 was not: with the lbe
model it dropped stretches of 2–9 s of speech, and the longer the window the more it dropped
(MAT 1: 2,102 transcript chars with 20 s windows, 2,454 with 10 s, 2,499 with 6 s, against
2,545 from verse mode).  The skn model was not affected, so it depends on the model.

So chapter alignment is now only a way to find verse timestamps: `timestamps: chapter_align`, in
`cmd/delineation/chapter_align`.  It force-aligns each chapter's verse text with the trained model
(training2 `model_base`) as in 4.1 and 4.3, and writes each verse's begin and end, padded as
mms_align pads them, to the `scripts` table.  `speech_to_text: qa_align` then transcribes and
aligns each verse clip as it always has.  It writes no word timestamps, so it can't prepare a
dataset for training.  `chapter_align.py` reads one request a line:

```json
{"audio": "/path/B01___05.wav", "verses": ["text of verse 1", "..."], "window": 20, "stride": 2}
```

and returns the aligned chars of each verse, with chapter times:

```json
{"verses": [[{"char": "a", "start": 0.42, "end": 0.46, "score": -0.03}, ...], ...]}
```

A chapter-long transcript for OBT (section 5) would need windows cut at pauses, or short enough
for the model, rather than 20 s.

## 5. OBT alignment

All of this is in Go, in a new package `cmd/speech_to_text/obt_align`.  It reads the source text
from the database (`scripts` and `words`, as usual) and the transcript characters from section 4.2.

### 5.1 Normalising both sides

Lower case, Unicode NFC, punctuation removed, spaces kept.  Optionally strip diacritics and tone
marks (`obt_strip_marks`), because the model may write them less consistently than the printed
text.  Test with and without.

Keep a map from each normalised character back to its source word, and to its transcript
character and time.

### 5.2 Aligning

An OBT is a translation, so long stretches won't match even when nothing is wrong.  The alignment
must therefore lean on the parts that are reliable:

1. **Anchors.**  Find word pairs, source word to transcript word, that are long and match exactly
   or nearly (edit distance at most 1 for 5–8 letters, 2 for longer).  Proper names and numbers
   are the best anchors.  A word that occurs many times in the chapter is used only where its
   order is unambiguous.
2. **Keep the anchors in order.**  Take the largest set of anchors that run forward in both texts
   (longest increasing subsequence).  An anchor out of order is dropped, not trusted.
3. **Between anchors**, align characters with the existing `utility/sequence_align.Align`.  If
   Myers diff (insert and delete only) gives poor results on paraphrase, try Needleman–Wunsch with
   a substitution cost, restricted to the span between two anchors.

The result is a mapping from source characters to transcript characters.  Most source characters
have no partner, and that is expected.

### 5.3 Verse boundaries

For each boundary between verse `v` and verse `v+1` in the source:

1. **Locate it in the transcript.**
   - If the last character of `v` or the first of `v+1` is aligned, use that position.
   - Otherwise estimate it between the nearest anchors on each side, in proportion to the source
     characters between them.
2. **Move it to a pause.**  Look for the longest gap between transcript characters within
   `±obt_snap_seconds` (start at 2 s) of that position, and put the boundary in the middle of it.
   A pause of at least 0.3 s counts.
3. **Record how it was found.**  `anchored`, `estimated` or `snapped`.  The report shows this, and
   it tells a reviewer how far to trust the time.

Every transcript character then falls inside exactly one verse.  Characters heard but not in the
source simply stay in the verse they fall in.  That is the question the asr_align README left open.

**Verse bridges.**  Oral translators sometimes merge verses or change their order.  If two
boundaries land on the same pause, or a verse ends up shorter than a minimum (say 1 s) with no
anchor inside it, report the verses together as a bridge (`3-4`) instead of forcing a split.

### 5.4 Review flags

A raw character diff would flag almost everything, because the two languages differ.  So the
flags compare each verse with the rest of its chapter, and they look for things a translation
should keep:

| Flag | Meaning |
|---|---|
| `missing_anchor` | A name or number in the source verse has no match in that verse's audio. |
| `low_similarity` | The verse's matched-character share is far below the chapter median (for example under half of it). |
| `length` | The verse's duration, compared with its source length, is far from the chapter's usual ratio.  Suggests something left out or added. |
| `unanchored_gap` | A long stretch of audio (say over 15 s) with no anchor at all. |
| `bridge` | Verses reported together (section 5.3). |

Each flag gives the verse and the time range, so the reviewer can play just that part.  The
thresholds are request settings with defaults, to be tuned on real OBT data.

This is a separate OBT score.  It does not change the qa_align scoring.

## 6. Data

New tables, created by `obt_align`, chapter times throughout:

```sql
CREATE TABLE obt_verses (
  script_id INTEGER NOT NULL PRIMARY KEY,
  begin_ts REAL NOT NULL,
  end_ts REAL NOT NULL,
  begin_method TEXT NOT NULL,     -- anchored | estimated | snapped
  end_method TEXT NOT NULL,
  bridge TEXT,                    -- e.g. '3-4', or NULL
  similarity REAL NOT NULL,       -- matched source chars / source chars
  flags TEXT                      -- comma list from section 5.4
);
CREATE TABLE obt_anchors (
  script_id INTEGER NOT NULL,
  word_id INTEGER NOT NULL,       -- the source word
  transcript_seq INTEGER NOT NULL,-- first transcript char of the matched word
  begin_ts REAL NOT NULL,
  end_ts REAL NOT NULL,
  distance INTEGER NOT NULL       -- edit distance of the match
);
```

The transcript also goes into the existing tables, split at the verse boundaries:
`scripts_qa_align.transcript` and `transcript_chars_qa_align`.  That way the compare report's
transcript view and its karaoke work for OBT unchanged.  `chars_qa_align` and `words_qa_align`
stay empty for OBT, because no source word was heard as such.  The reports must allow for that.

In whole-chapter mode for ordinary QA (section 4.3), all four qa_align tables are filled as now.

## 7. Request and pipeline

New `speech_to_text` fields:

```yaml
speech_to_text:
  qa_align: true
  qa_align_chapter: true   # transcribe whole chapters, section 4; no verse timestamps needed
  obt_align: true          # section 5; needs qa_align_chapter
  obt_strip_marks: false
  obt_snap_seconds: 2.0
```

Validation (`request/validate/depend.go`):
- `obt_align` needs `qa_align_chapter`.
- `qa_align_chapter` needs `qa_align`, and can't be combined with `qa_align_phrases`.
- `obt_align` needs text, a trained model for `language_iso`, and doesn't need a forced
  alignment step.

The OBT run, the second of the two OBT runs:

1. Load the source text of the related language, and the OBT audio.
2. No forced alignment and no training.  The adapter is the one trained for `language_iso`, found
   by `request.ModelS3PrefixAndPath` as now.
3. Whole-chapter qa_align with `align: false`.
4. OBT alignment.
5. Report and timestamps.

**Report.**  A per-verse page in the style of the compare report: source text, the transcript
segment, begin and end times with their method, similarity, flags, and the shared audio player
(play the verse, or the flagged range).  Matched anchors are highlighted instead of diff marks,
because the differences are mostly expected.  The verse times can also go out through
`cmd/output/timestamp_rpt`.

## 8. Phases

1. **Chapter transcription.**  Section 4.1–4.2 and 4.4.  Test on N2MGUPNG, where verse qa_align
   results exist: the chapter transcript should be about as accurate, with a speed figure for
   RunPod and the Mac.
2. **Chapter forced alignment for ordinary QA.**  Section 4.3.  Compare against verse-mode
   qa_align with the accuracy test in `cmd/output/proofing_rpt/accuracy_test`.  If it's as good,
   decide whether it becomes the default.
3. **OBT alignment and verse times.**  Section 5.1–5.3 and section 6.  Test where the answer is
   known: take a dataset with good verse times, and run `obt_align` with
   (a) its own text, which should reproduce the times almost exactly, and
   (b) a different translation in the same language or a close one, which shows how well the
   method copes with paraphrase.
4. **Flags and report.**  Section 5.4 and 7.  Tune thresholds on a real OBT.
5. **Delete `legacy/mms/asr_align`.**

## 9. When uroman would be needed

Not in the plan above.  Only if:
- the source text is in a different script from the trained model's orthography, or
- the OBT was translated from a language other than the one the model was trained on.

In that case, romanise both sides with uroman before section 5.1.  The rest is unchanged.

## 10. Open questions

1. **Names in scripts without capitals.**  Capitals mark names in Latin script.  In Thai, Lao,
   Khmer and others, how should names be found?  Options: a list of Bible names per language,
   or rely on rare long words that match.
2. **Verse numbering.**  Does an OBT follow the source's verse numbering, apart from bridges?
3. **Strip marks by default?**  Decide after testing both.
4. **Chapter mode as the default** for ordinary QA if phase 2 shows it's as good.
5. **Starting thresholds** for the flags in section 5.4.
6. **A test OBT.**  Which dataset, with which related language?
