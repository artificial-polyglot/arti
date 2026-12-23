import os
os.environ["PYTORCH_ENABLE_MPS_FALLBACK"] = "1"
import sys
import glob
import json
import time
from transformers import Wav2Vec2ForCTC
from transformers import AutoProcessor
from transformers import Wav2Vec2Config
import torch
import torchaudio
import soundfile as sf
#from transformers.models.wav2vec2.modeling_wav2vec2 import WAV2VEC2_ADAPTER_SAFE_FILE
from safetensors.torch import load_file
sys.path.insert(0, os.path.abspath(os.path.join(os.environ['GOPROJ'], 'logger')))
from error_handler import setup_error_handler
sys.path.insert(0, os.path.join(os.environ['GOPROJ'], 'utility', 'text_normalize'))
from text_normalize import normalizeText
sys.path.insert(0, os.path.join(os.environ['GOPROJ'], 'utility', 'cpu_limit'))
from cpu_limit import limitThreads


## Documentation used to write this program
## https://huggingface.co/docs/transformers/main/en/model_doc/mms
## This program is NOT reentrant because of torch.cuda.empty_cache()

setup_error_handler()
limitThreads()

def isSupportedLanguage(modelId:str, lang:str):
    processor = AutoProcessor.from_pretrained(modelId)
    dict = processor.tokenizer.vocab.keys()
    for l in dict:
        if l == lang:
            return True
    return False

def ensureMinimumTensorSize(batch, minTensorLength, padValue):
    tensor = batch.input_values
    batch_size = tensor.shape[0]
    originalLen = tensor.shape[-1]
    if originalLen < minTensorLength:
        paddingNeeded = minTensorLength - originalLen
        tensor = torch.nn.functional.pad(tensor, (0, paddingNeeded), mode='constant', value=padValue)
        batch['input_values'] = tensor
        mask = torch.zeros((batch_size, minTensorLength), dtype=torch.long)
        mask[:, :originalLen] = 1
        batch['attention_mask'] = mask
    return batch


if len(sys.argv) < 4:
    print("Usage: qa_align.py {iso639-3} {mms|mms_adapters|<model base>} {model directory}", file=sys.stderr)
    sys.exit(1)
lang = sys.argv[1]
model_type = sys.argv[2]
model_dir = sys.argv[3]      # where Go downloaded the trained model; not used for "mms"

def findOne(pattern):
    matches = glob.glob(os.path.join(model_dir, pattern))
    if len(matches) != 1:
        raise FileNotFoundError(f"Expected exactly one {pattern} in {model_dir}, found {len(matches)}: {matches}")
    return matches[0]

if model_type.lower() == "mms":                     # plain mms-1b-all, no training
    modelId = "facebook/mms-1b-all"
    if not isSupportedLanguage(modelId, lang):
        print(lang, "is not supported by", modelId, file=sys.stderr)
    processor = AutoProcessor.from_pretrained(modelId, target_lang=lang)
    model = Wav2Vec2ForCTC.from_pretrained(modelId, target_lang=lang, ignore_mismatched_sizes=True)
else:
    if not os.path.isdir(model_dir):
        raise FileNotFoundError(f"Model directory not found: {model_dir}")
    if glob.glob(os.path.join(model_dir, "adapter.*.safetensors")):
        # MMS adapter (verse- or word-trained) on top of mms-1b-all
        adapterFile = findOne("adapter.*.safetensors")
        processorDir = findOne("processor_*")
        print("Loading adapter", adapterFile, file=sys.stderr, flush=True)
        processor = AutoProcessor.from_pretrained(processorDir, local_files_only=True)
        model = Wav2Vec2ForCTC.from_pretrained("facebook/mms-1b-all", local_files_only=True)
        hiddenSize = model.lm_head.weight.shape[1]
        model.lm_head = torch.nn.Linear(hiddenSize, len(processor.tokenizer))
        result = model.load_state_dict(load_file(adapterFile), strict=False)
        if result.unexpected_keys:
            raise ValueError(f"Adapter file has weights the model doesn't: {result.unexpected_keys[:5]}")
    else:
        # fully fine-tuned model saved with save_pretrained (mms-300m, mms-1b, Omnilingual, raw)
        print("Loading model", model_dir, file=sys.stderr, flush=True)
        processor = AutoProcessor.from_pretrained(model_dir, local_files_only=True)
        config = Wav2Vec2Config.from_pretrained(model_dir, local_files_only=True)
        model = Wav2Vec2ForCTC.from_pretrained(model_dir, config=config, local_files_only=True)
model.eval()

if torch.cuda.is_available():
    device = 'cuda'
elif torch.backends.mps.is_available():
    device = 'mps'
else:
    device = 'cpu'

model = model.to(device)
vocab = processor.tokenizer.get_vocab()
id2char = {v: k for k, v in vocab.items()}

# Batching.  Each request is a chapter's clips.  The model runs on BATCH_CLIPS clips at a time,
# sorted by length so little padding is added, and at most BATCH_SECONDS of padded audio.  The
# padding is masked (attention_mask), and each clip's frames are cut back to its own length before
# forced alignment, so the batch changes only floating-point rounding.  A model whose
# feat_extract_norm is "group" takes no attention mask, so its padding would change its output:
# it is run one clip at a time.
unbatched = model.config.feat_extract_norm == "group"
if unbatched:
    BATCH_CLIPS, BATCH_SECONDS = 1, float("inf")
elif device == 'cuda':
    BATCH_CLIPS, BATCH_SECONDS = 32, 240.0
else:
    BATCH_CLIPS, BATCH_SECONDS = 8, 60.0
blank = processor.tokenizer.pad_token_id  # CTC blank index
delimiter = processor.tokenizer.word_delimiter_token  # '|', a space in the transcript

# Timing: seconds spent per stage, summed over clips and printed every TIMING_EVERY clips and at
# the end.  "wait" is the time between sending one chapter's results and receiving the next
# chapter, i.e. Go's share (setup of the chapter, database writes, the pipe).
TIMING_EVERY = 1000
timing = {"wait": 0.0, "read": 0.0, "model": 0.0, "align": 0.0, "audio": 0.0}
numClips = 0
numBatches = 0

def sync():
    if device == 'cuda':
        torch.cuda.synchronize()
    elif device == 'mps':
        torch.mps.synchronize()

def printTiming():
    if numClips == 0:
        return
    total = sum(v for k, v in timing.items() if k != "audio")
    parts = ", ".join(f"{k} {timing[k] / numClips * 1000:.1f}" for k in ("wait", "read", "model", "align"))
    print(f"qa_align timing: {numClips} clips in {numBatches} batches, {timing['audio'] / numClips:.2f} s audio each, "
          f"ms per clip: {parts}, total {total / numClips * 1000:.1f} "
          f"(model {timing['model'] / total * 100:.0f}%, align {timing['align'] / total * 100:.0f}%, "
          f"wait {timing['wait'] / total * 100:.0f}%)", file=sys.stderr, flush=True)

def readClip(clip):
    audioFile = clip['audio']
    if clip.get('clip'):
        # A clip of the chapter wav, read at exactly its timestamps (end_ts 0 is the end of the file)
        start = round(clip['begin_ts'] * 16000)
        stop = round(clip['end_ts'] * 16000) if clip['end_ts'] > 0 else None
        sample, sampleRate = sf.read(audioFile, start=start, stop=stop, dtype="float32")
    else:
        sample, sampleRate = sf.read(audioFile, dtype="float32")
    if sampleRate != 16000:
        raise ValueError(f"{audioFile}: expected 16000 Hz audio, got {sampleRate}")
    if sample.ndim > 1:          # just in case a clip is stereo
        sample = sample.mean(axis=1)
    return sample

def prepareInput(sample):
    # Each clip is normalized by the processor on its own, as when clips were sent one at a time,
    # so a clip's input values do not depend on the others in its batch.
    inputs = processor(sample, sampling_rate=16_000, return_tensors="pt")
    if unbatched:
        inputs.pop("attention_mask", None)
    inputs = ensureMinimumTensorSize(inputs, 3200, 0)
    values = inputs['input_values'][0]
    mask = inputs['attention_mask'][0] if 'attention_mask' in inputs else None
    return values, mask

def makeBatches(lengths):
    # Indexes of the clips, longest first, grouped into batches within BATCH_CLIPS and BATCH_SECONDS
    order = sorted(range(len(lengths)), key=lambda i: lengths[i], reverse=True)
    batches = []
    batch = []
    for i in order:
        # the batch is padded to its first (longest) clip
        if batch and (len(batch) >= BATCH_CLIPS or lengths[batch[0]] * (len(batch) + 1) / 16000 > BATCH_SECONDS):
            batches.append(batch)
            batch = []
        batch.append(i)
    if batch:
        batches.append(batch)
    return batches

def runBatch(prepared, batch):
    # Returns each clip's log_probs [1, T_i, V] and logits argmax [1, T_i], trimmed to its own frames
    maxLen = max(prepared[i][0].shape[-1] for i in batch)
    values = torch.zeros((len(batch), maxLen), dtype=prepared[batch[0]][0].dtype)
    mask = torch.zeros((len(batch), maxLen), dtype=torch.long)
    for row, i in enumerate(batch):
        v, m = prepared[i]
        values[row, :v.shape[-1]] = v
        mask[row, :v.shape[-1]] = m if m is not None else 1
    inputs = {'input_values': values.to(device)}
    if not unbatched:
        inputs['attention_mask'] = mask.to(device)
    with torch.no_grad():
        logits = model(**inputs).logits # [B, T, V]
    log_probs = torch.nn.functional.log_softmax(logits, dim=-1)
    pred_ids = torch.argmax(logits, dim=-1)          # [B, T]
    outputs = []
    for row, i in enumerate(batch):
        length = prepared[i][0].shape[-1]
        frames = int(model._get_feat_extract_output_lengths(torch.tensor(length)).item())
        outputs.append((log_probs[row:row + 1, :frames].contiguous(), pred_ids[row:row + 1, :frames]))
    return outputs

def transcriptChars(log_probs, pred_ids, frame_duration):
    # The transcript's chars, each with the frames greedy decoding took it from: a run of frames
    # with one token is one char, blank frames are dropped, and '|' is a space, as batch_decode
    # makes the transcript.  start and end are seconds within the clip (end is exclusive, as in
    # merge_tokens), and score is the char's mean log probability over its frames, as in forced_align.
    ids = pred_ids[0].tolist()
    chosen = log_probs[0].gather(1, pred_ids[0].unsqueeze(1)).squeeze(1).tolist()
    chars = []
    f = 0
    while f < len(ids):
        g = f
        while g < len(ids) and ids[g] == ids[f]:
            g += 1
        if ids[f] != blank:
            char = id2char[ids[f]]
            chars.append({
                'char': ' ' if char == delimiter else char,
                'start': f * frame_duration,
                'end': g * frame_duration,
                'score': sum(chosen[f:g]) / (g - f)
            })
        f = g
    # batch_decode strips the transcript's leading and trailing spaces
    while chars and chars[0]['char'] == ' ':
        chars.pop(0)
    while chars and chars[-1]['char'] == ' ':
        chars.pop()
    return chars

def alignClip(sample, reference_text, log_probs, pred_ids):
    transcript = processor.batch_decode(pred_ids)[0] # collapses repeats, drops blank, '|' -> space
    # Each frame is typically 20ms (model-dependent)
    frame_duration = (len(sample) / 16000) / log_probs.shape[1] # recent change Claude 8/24/26
    transcript_chars = transcriptChars(log_probs, pred_ids, frame_duration)
    # Convert reference text to token indices using your adapter vocab
    normalized = normalizeText(reference_text)
    tokens = [vocab[c] for c in normalized if c in vocab]
    char_timestamps = []
    if len(tokens) == 0:
        # Empty (or entirely out-of-vocab) reference text - forced_align chokes
        # on a zero-length target tensor, so skip alignment for this verse
        # rather than crashing the whole run.
        pass
    else:
        tokens_tensor = torch.tensor([tokens]).to(device)
        try:
            # forced_align returns frame-level token alignments
            frame_alignment, scores = torchaudio.functional.forced_align(
                log_probs,
                tokens_tensor,
                blank=blank
            )
            token_boundaries = torchaudio.functional.merge_tokens(
                frame_alignment[0], scores[0], blank=blank
            )
            # Collect timestamps and fa_score
            for token in token_boundaries:
                char = id2char[token.token]
                start = token.start * frame_duration
                end = token.end * frame_duration
                char_timestamps.append({
                    'char': char,
                    'start': start,
                    'end': end,
                    'score': token.score
                })
        except RuntimeError as e:
            # CTC forced_align can't run when the reference text has more
            # characters than the audio segment has frames (short verse,
            # long text) - skip alignment for this verse rather than
            # crashing the whole run.
            print(f"forced_align failed, skipping verse: {e}", file=sys.stderr)
    return {
        "transcript": transcript,
        "transcript_chars": transcript_chars,
        "alignment": char_timestamps,
    }

lastSent = None
for line in sys.stdin:
    tStart = time.perf_counter()
    if lastSent is not None:
        timing["wait"] += tStart - lastSent
    clips = json.loads(line)['clips']
    samples = [readClip(c) for c in clips]
    prepared = [prepareInput(s) for s in samples]
    tRead = time.perf_counter()
    timing["read"] += tRead - tStart
    results = [None] * len(clips)
    for batch in makeBatches([p[0].shape[-1] for p in prepared]):
        tBatch = time.perf_counter()
        outputs = runBatch(prepared, batch)
        sync()
        tModel = time.perf_counter()
        for i, (log_probs, pred_ids) in zip(batch, outputs):
            results[i] = alignClip(samples[i], clips[i]['text'], log_probs, pred_ids)
        tAlign = time.perf_counter()
        timing["model"] += tModel - tBatch
        timing["align"] += tAlign - tModel
        numBatches += 1
        before = numClips
        numClips += len(batch)
        if numClips // TIMING_EVERY > before // TIMING_EVERY:
            printTiming()
    timing["audio"] += sum(len(s) for s in samples) / 16000
    sys.stdout.write(json.dumps(results))
    sys.stdout.write("\n")
    sys.stdout.flush()
    lastSent = time.perf_counter()
printTiming()

## Testing
## cd Documents/go2/dataset/mms
## conda activate mms_asr
## python mms_asr.py eng
## /Users/gary/FCBH2024/download/ENGWEB/ENGWEBN2DA-mp3-64/B02___01_Mark________ENGWEBN2DA.wav



