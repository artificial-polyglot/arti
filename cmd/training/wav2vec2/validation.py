import os
import random
import sys
import torch
from io import BytesIO
from data_preparation import encodeSample, calcMinTensor
from common import ensureMinimumTensorSize
sys.path.insert(0, os.path.join(os.environ['GOPROJ'], 'utility', 'text_normalize'))
from text_normalize import normalizeText

# The validation set is the samples that pruning removed from training, so the model never trains
# on them.  Each sample is in the "fa_score" group (pruned_data), the "silence" group
# (pruned_silence), or both.  "all" is every validation sample counted once.
# Headings (verse_str '0') are left out: they are pruned because they are headings, not because
# of their fa_score, and they are often not read.
# Word samples have no validation set; training then runs every epoch.
#
# The "verse" group is different: it is up to TRAINED_VERSE_COUNT whole verses that training does
# use, none of their phrases pruned, each transcribed from the same clip that ASR is given.  Its
# CER is ideally near zero, and a rise means the model has started to drop words when it hears a
# whole verse, which the phrase groups cannot show.  It is not counted in "all".
#
# The "verse_phrases" result is the same verses transcribed a second way: each of the verse's phrases
# is transcribed alone and the transcripts are joined.  Comparing it with "verse" shows whether
# errors come from hearing a whole verse at once (then ASR on shorter pieces would avoid them) or
# from the model itself (both are high).  Phrase samples only; it plays no part in stopping.
#
# The "verse_gaps" result is a third way, the one a production ASR could use: the verse is cut at its
# phrases, but every second of the verse is transcribed.  A gap between phrases shorter than
# GAP_PIECE_SEC is split at its middle, each phrase taking half; a longer gap is a piece of its own,
# with no text, so anything heard in it counts as an insertion.  Its cuts differ slightly from the
# training cuts, so comparing it with "verse_phrases" also shows how much of that near-zero CER is
# the model recalling its exact training clips.  Phrase samples only; it plays no part in stopping.

VALIDATION_GROUPS = ("fa_score", "silence", "all", "verse")
VALIDATION_MAX_BATCH = 64
TRAINED_VERSE_COUNT = 500
TRAINED_VERSE_SEED = 42     # the same verses are chosen in every run of a dataset
WORST_VERSE_COUNT = 10      # the verses with the most edits, recorded each epoch to explain verse CER
VERSE_LENGTH_BUCKETS = ((0, 10), (10, 20), (20, None))  # seconds of audio, for verse CER by length
SAMPLE_RATE = 16000
GAP_PIECE_SEC = 1.0         # in verse_gaps, a gap between phrases this long is transcribed on its own
PIECE_SETS = ("verse_phrases", "verse_gaps")

PHRASE_QUERY = """
    SELECT s.book_id || ' ' || s.chapter_num || ':' || s.verse_str || '.' || p.phrase_num AS ref,
        s.audio_file, p.begin_ts, p.end_ts, p.text,
        p.phrase_id IN (SELECT phrase_id FROM pruned_data) AS fa_pruned,
        p.phrase_id IN (SELECT phrase_id FROM pruned_silence) AS silence_pruned
    FROM phrases p
    JOIN scripts s ON s.script_id = p.script_id
    WHERE s.verse_str != '0'
    AND (p.phrase_id IN (SELECT phrase_id FROM pruned_data)
        OR p.phrase_id IN (SELECT phrase_id FROM pruned_silence))
    ORDER BY p.end_ts - p.begin_ts
    """

VERSE_QUERY = """
    SELECT s.book_id || ' ' || s.chapter_num || ':' || s.verse_str AS ref,
        s.audio_file, s.script_begin_ts, s.script_end_ts, GROUP_CONCAT(w.word, ' ' ORDER BY w.word_id) AS text,
        s.script_id IN (SELECT script_id FROM pruned_data) AS fa_pruned,
        s.script_id IN (SELECT script_id FROM pruned_silence) AS silence_pruned
    FROM scripts s
    JOIN words w ON w.script_id = s.script_id
    WHERE w.ttype = 'W' AND s.verse_str != '0'
    AND (s.script_id IN (SELECT script_id FROM pruned_data)
        OR s.script_id IN (SELECT script_id FROM pruned_silence))
    GROUP BY s.script_id
    ORDER BY s.script_end_ts - s.script_begin_ts
    """

# Verses that are trained: not headings, and no part pruned.  For phrase samples, the verse must
# have phrases and none of them pruned; for verse samples, the verse itself is not pruned.
TRAINED_VERSE_QUERY = """
    SELECT s.script_id, s.book_id || ' ' || s.chapter_num || ':' || s.verse_str AS ref,
        s.audio_file, s.script_begin_ts, s.script_end_ts, GROUP_CONCAT(w.word, ' ' ORDER BY w.word_id) AS text
    FROM scripts s
    JOIN words w ON w.script_id = s.script_id
    WHERE w.ttype = 'W' AND s.verse_str != '0'
    AND {trained}
    GROUP BY s.script_id
    ORDER BY s.script_id
    """
TRAINED_PHRASES = """EXISTS (SELECT 1 FROM phrases p WHERE p.script_id = s.script_id)
    AND NOT EXISTS (SELECT 1 FROM phrases p WHERE p.script_id = s.script_id
        AND (p.phrase_id IN (SELECT phrase_id FROM pruned_data)
            OR p.phrase_id IN (SELECT phrase_id FROM pruned_silence)))"""
VERSE_PHRASE_QUERY = """
    SELECT phrase_num, begin_ts, end_ts, text FROM phrases WHERE script_id = ? ORDER BY phrase_num
    """
TRAINED_VERSES = """s.script_id NOT IN (SELECT script_id FROM pruned_data)
    AND s.script_id NOT IN (SELECT script_id FROM pruned_silence)"""


class ValidationSample:
    def __init__(self, reference, inputValues, attentionMask, text, faPruned, silencePruned, trainedVerse=False,
                 verseKey=None, pieceSet=None, pieceNum=None):
        self.reference = reference
        self.inputValues = inputValues          # 1-D float tensor, already normalized by the processor
        self.attentionMask = attentionMask      # 0 for the padding added to reach minAudioSec, as in training
        self.text = text                        # normalized reference text
        self.faPruned = faPruned
        self.silencePruned = silencePruned
        self.trainedVerse = trainedVerse        # in the "verse" group only
        self.verseKey = verseKey                # script_id of a trained verse, on the verse and its pieces
        self.pieceSet = pieceSet                # one of PIECE_SETS on a piece of a trained verse, which is in no group
        self.pieceNum = pieceNum                # the piece's order within its verse


def prepareValidationSet(scriptsDB, audioDir, sampleType, processor, minAudioSec):
    """Returns the pruned samples and the trained verses as a list of ValidationSample, or None when
    sampleType has no validation set.  It must run before scriptsDB is closed."""
    if sampleType == "phrase":
        (query, trained) = (PHRASE_QUERY, TRAINED_PHRASES)
    elif sampleType == "verse":
        (query, trained) = (VERSE_QUERY, TRAINED_VERSES)
    else:
        return None
    (minTensorLength, _) = calcMinTensor(minAudioSec, torch.float32)
    vocab = processor.tokenizer.get_vocab()
    unkId = processor.tokenizer.unk_token_id

    def makeSample(reference, audioFile, beginTS, endTS, text, faPruned, silencePruned, trainedVerse,
                   verseKey=None, pieceSet=None, pieceNum=None):
        # encodeSample is the training path, so validation audio is prepared exactly as training audio
        (inputValuesBlob, _, _, _, _) = encodeSample(reference, audioFile, beginTS, endTS, text,
                                                      audioDir, processor, vocab, unkId)
        inputValues = torch.load(BytesIO(inputValuesBlob))
        inputValues, attentionMask = ensureMinimumTensorSize(inputValues, minTensorLength, 0)
        return ValidationSample(reference, inputValues, attentionMask, cleanText(normalizeText(text)),
                                bool(faPruned), bool(silencePruned), trainedVerse, verseKey, pieceSet, pieceNum)

    samples = []
    for (reference, audioFile, beginTS, endTS, text, faPruned, silencePruned) in scriptsDB.select(query, ()):
        if endTS > beginTS:
            samples.append(makeSample(reference, audioFile, beginTS, endTS, text, faPruned, silencePruned, False))
    verses = [row for row in scriptsDB.select(TRAINED_VERSE_QUERY.format(trained=trained), ()) if row[4] > row[3]]
    if len(verses) > TRAINED_VERSE_COUNT:
        verses = random.Random(TRAINED_VERSE_SEED).sample(verses, TRAINED_VERSE_COUNT)
    for (scriptId, reference, audioFile, beginTS, endTS, text) in verses:
        samples.append(makeSample(reference, audioFile, beginTS, endTS, text, False, False, True, scriptId))
        if sampleType == "phrase":
            phrases = [(b, e, t) for (_, b, e, t) in scriptsDB.select(VERSE_PHRASE_QUERY, (scriptId,)) if e > b]
            for (pieceSet, pieces) in (("verse_phrases", phrases), ("verse_gaps", cutWithGaps(phrases))):
                for n, (pBegin, pEnd, pText) in enumerate(pieces, 1):
                    samples.append(makeSample(f"{reference}.{n}", audioFile, pBegin, pEnd, pText,
                                              False, False, False, scriptId, pieceSet, n))
    counts = {g: sum(1 for s in samples if inGroup(s, g)) for g in VALIDATION_GROUPS}
    for pieceSet in PIECE_SETS:
        counts[pieceSet] = sum(1 for s in samples if s.pieceSet == pieceSet)
    print("validation samples", counts)
    return samples


def cutWithGaps(phrases):
    """Cuts a verse at its phrases so that no audio between the first and last phrase is left out.
    phrases is [(begin_ts, end_ts, text)] in order.  A gap shorter than GAP_PIECE_SEC is split at its
    middle; a longer gap becomes a piece with no text.  Returns [(begin_ts, end_ts, text)]."""
    pieces = []
    for i, (begin, end, text) in enumerate(phrases):
        if i > 0:
            prevEnd = phrases[i - 1][1]
            gap = begin - prevEnd
            if gap >= GAP_PIECE_SEC:
                pieces.append((prevEnd, begin, ""))
            elif gap > 0:
                middle = (prevEnd + begin) / 2
                (pBegin, _, pText) = pieces[-1]
                pieces[-1] = (pBegin, middle, pText)
                begin = middle
        pieces.append((begin, end, text))
    return pieces


def runValidation(model, processor, samples, batchSizeMB, useBF16):
    """Greedy ASR on every validation sample, as mms_asr.py does without a decoder.
    Returns {group: {"cer", "num_samples", "empty_fraction"}} for each of VALIDATION_GROUPS."""
    # MPS keeps memory for every input shape it has run, and emptying its cache does not free it.
    # Validation's 1694 batch lengths took P2LBEBTI's Mac runs past the memory limit after epoch 1
    # (run 00017 and its rerun, 2026-11-23), so on MPS each batch is padded to a multiple of half a
    # second, giving about 96 shapes.  The padding is masked, as within-batch padding already is.
    # CUDA batches are unchanged.
    padMultiple = 8000 if model.device.type == "mps" else None
    model.eval()
    transcripts = []
    with torch.no_grad():
        for batch in validationBatches(samples, batchSizeMB):
            features = [{"input_values": s.inputValues, "attention_mask": s.attentionMask} for s in batch]
            padded = processor.pad(features, padding=True, pad_to_multiple_of=padMultiple, return_tensors="pt")
            inputs = {k: v.to(model.device) for k, v in padded.items()}
            with torch.autocast(device_type=model.device.type, dtype=torch.bfloat16, enabled=useBF16):
                logits = model(**inputs).logits
            ids = torch.argmax(logits, dim=-1).cpu()
            # Frames that come from padding are cut off, so a batch decodes as single samples do.
            frameLens = model._get_feat_extract_output_lengths(padded["attention_mask"].sum(-1))
            for i, sample in enumerate(batch):
                text = processor.decode(ids[i, :int(frameLens[i])])
                transcripts.append((sample, cleanText(text)))
    if torch.cuda.is_available():
        torch.cuda.empty_cache()
    elif torch.backends.mps.is_available():
        torch.mps.empty_cache()
    model.train()
    return summarize(transcripts)


def validationBatches(samples, batchSizeMB):
    """Samples are sorted by length, so each batch is a run of similar lengths padded to its last."""
    ordered = sorted(samples, key=lambda s: s.inputValues.numel())
    batch = []
    for s in ordered:
        paddedMB = s.inputValues.element_size() * s.inputValues.numel() * (len(batch) + 1) / (1024 * 1024)
        if batch and (len(batch) >= VALIDATION_MAX_BATCH or paddedMB > batchSizeMB):
            yield batch
            batch = []
        batch.append(s)
    if batch:
        yield batch


def summarize(transcripts):
    scored = [(sample, asrText, levenshtein(sample.text, asrText)) for sample, asrText in transcripts]
    result = {}
    for group in VALIDATION_GROUPS:
        edits = 0
        refLen = 0
        empty = 0
        count = 0
        for sample, asrText, sampleEdits in scored:
            if not inGroup(sample, group):
                continue
            count += 1
            edits += sampleEdits
            refLen += len(sample.text)
            if asrText == "":
                empty += 1
        result[group] = {
            "cer": round(edits / refLen, 4) if refLen > 0 else None,
            "num_samples": count,
            "empty_fraction": round(empty / count, 4) if count > 0 else None,
        }
    result["verse"].update(verseDiagnostics([r for r in scored if r[0].trainedVerse]))
    for pieceSet in PIECE_SETS:
        joined = joinVersePieces(scored, pieceSet)
        if joined:
            refLen = sum(len(s.text) for s, _, _ in joined)
            result[pieceSet] = {
                "cer": round(sum(e for _, _, e in joined) / refLen, 4) if refLen > 0 else None,
                "num_samples": len(joined),
                "empty_fraction": round(sum(1 for _, a, _ in joined if a == "") / len(joined), 4),
            }
            result[pieceSet].update(verseDiagnostics(joined))
    return result


def joinVersePieces(scored, pieceSet):
    """For each trained verse that has pieces in pieceSet, joins the piece transcripts in order and
    scores them against the verse's text.  Returns (verse sample, joined transcript, edits)."""
    verses = {s.verseKey: s for s, _, _ in scored if s.trainedVerse}
    pieces = {}
    for sample, asrText, _ in scored:
        if sample.pieceSet == pieceSet and sample.verseKey in verses:
            pieces.setdefault(sample.verseKey, []).append((sample.pieceNum, asrText))
    result = []
    for key, parts in pieces.items():
        verse = verses[key]
        asrText = cleanText(" ".join(text for _, text in sorted(parts)))
        result.append((verse, asrText, levenshtein(verse.text, asrText)))
    return result


def verseDiagnostics(rows):
    """Shows whether verse CER comes from a few verses that lose much of their text, or from small
    errors in many verses: the share of all verse edits in the worst verses, the worst verses with
    their transcripts, and CER by audio length.  missing_chars is the reference length less the
    transcript length, so a large value means text was dropped."""
    if not rows:
        return {}
    totalEdits = sum(edits for _, _, edits in rows)
    rows.sort(key=lambda r: r[2], reverse=True)
    worst = rows[:WORST_VERSE_COUNT]
    byLength = {}
    for (low, high) in VERSE_LENGTH_BUCKETS:
        inBucket = [r for r in rows if low <= seconds(r[0]) and (high is None or seconds(r[0]) < high)]
        refLen = sum(len(s.text) for s, _, _ in inBucket)
        label = f"{low}-{high}s" if high is not None else f"{low}s+"
        byLength[label] = {
            "cer": round(sum(e for _, _, e in inBucket) / refLen, 4) if refLen > 0 else None,
            "num_samples": len(inBucket),
        }
    return {
        "worst_share": round(sum(e for _, _, e in worst) / totalEdits, 4) if totalEdits > 0 else None,
        "by_length": byLength,
        "worst": [{
            "ref": s.reference,
            "seconds": round(seconds(s), 1),
            "edits": edits,
            "ref_chars": len(s.text),
            "missing_chars": len(s.text) - len(asrText),
            "text": s.text,
            "asr": asrText,
        } for (s, asrText, edits) in worst if edits > 0],
    }


def seconds(sample):
    return sample.inputValues.numel() / SAMPLE_RATE


def inGroup(sample, group):
    if sample.pieceSet is not None:
        return False
    if group == "verse":
        return sample.trainedVerse
    if sample.trainedVerse:
        return False
    if group == "fa_score":
        return sample.faPruned
    if group == "silence":
        return sample.silencePruned
    return True


def cleanText(text):
    return " ".join(text.split())


def levenshtein(ref, hyp):
    """Char edit distance, the S+D+I that utility/diff counts for CER."""
    if len(ref) < len(hyp):
        ref, hyp = hyp, ref
    previous = list(range(len(hyp) + 1))
    for i, r in enumerate(ref, 1):
        current = [i]
        for j, h in enumerate(hyp, 1):
            current.append(min(previous[j - 1] + (r != h), previous[j] + 1, current[j - 1] + 1))
        previous = current
    return previous[-1]
