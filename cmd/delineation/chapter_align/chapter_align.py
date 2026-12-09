# Forced alignment of a whole chapter's verse text to its audio with a trained model, giving each
# verse's chars their times in the chapter.  Used by chapter_align.go, which turns them into verse
# timestamps.  It does no speech to text.
#
#   chapter_align.py {model directory}
#
# Each line on stdin is a request, and each line written to stdout is its result:
#   {"audio": chapter wav, "verses": [text of verse 1, ...], "window": 20, "stride": 2}
#   {"verses": [[{"char", "start", "end", "score"}, ...], ...]}
# A verse whose text has no char in the model's vocabulary gets an empty list, and every verse is
# empty when the alignment fails.  score is the char's mean log probability over its frames.
#
# The chapter's audio is cut into windows of `window` seconds that overlap by `stride` seconds on
# each side.  Each window is run through the model, and only the frames of its middle are kept, so
# the kept frames join into one chapter-long log_probs with no frame lost or repeated (as the
# Hugging Face ASR pipeline handles long audio).  The text of all the verses is then force-aligned
# to it in one call.  The windows are only for the alignment: a greedy transcript of them can drop
# much of the speech, depending on the model, which is why speech to text is left to qa_align.
import os
os.environ["PYTORCH_ENABLE_MPS_FALLBACK"] = "1"
import sys
import glob
import json
import torch
import torchaudio
import soundfile as sf
from transformers import Wav2Vec2ForCTC, AutoProcessor, Wav2Vec2Config
from safetensors.torch import load_file
sys.path.insert(0, os.path.abspath(os.path.join(os.environ['GOPROJ'], 'logger')))
from error_handler import setup_error_handler
sys.path.insert(0, os.path.join(os.environ['GOPROJ'], 'utility', 'text_normalize'))
from text_normalize import normalizeText

setup_error_handler()

if len(sys.argv) < 2:
    print("Usage: chapter_align.py {model directory}", file=sys.stderr)
    sys.exit(1)
model_dir = sys.argv[1]

def findOne(pattern):
    matches = glob.glob(os.path.join(model_dir, pattern))
    if len(matches) != 1:
        raise FileNotFoundError(f"Expected exactly one {pattern} in {model_dir}, found {len(matches)}: {matches}")
    return matches[0]

# The model is loaded as qa_align.py loads it
if not os.path.isdir(model_dir):
    raise FileNotFoundError(f"Model directory not found: {model_dir}")
if glob.glob(os.path.join(model_dir, "adapter.*.safetensors")):
    # MMS adapter on top of mms-1b-all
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
    # fully fine-tuned model saved with save_pretrained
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
alignDevice = 'cuda' if device == 'cuda' else 'cpu'   # forced_align has no MPS kernel
vocab = processor.tokenizer.get_vocab()
id2char = {v: k for k, v in vocab.items()}
blank = processor.tokenizer.pad_token_id  # CTC blank index
BATCH = 16 if device == 'cuda' else 4     # windows run through the model at once

FRAME_SAMPLES = 1
for s in model.config.conv_stride:
    FRAME_SAMPLES *= s                    # 320 samples, 20 ms a frame
FRAME_SECONDS = FRAME_SAMPLES / 16000

def readAudio(audioFile):
    sample, sampleRate = sf.read(audioFile, dtype="float32")
    if sampleRate != 16000:
        raise ValueError(f"{audioFile}: expected 16000 Hz audio, got {sampleRate}")
    if sample.ndim > 1:
        sample = sample.mean(axis=1)
    return sample

def chapterWindows(numSamples, windowSec, strideSec):
    # (startSample, keepFrom, keepTo) for each window.  keepFrom and keepTo are frames of the window,
    # keepTo None meaning its last frame.  Window starts are whole frames, so frame k of a window
    # is chapter frame start / FRAME_SAMPLES + k.
    window = round(windowSec * 16000 / FRAME_SAMPLES) * FRAME_SAMPLES
    stride = round(strideSec * 16000 / FRAME_SAMPLES) * FRAME_SAMPLES
    step = window - 2 * stride
    if step <= 0:
        raise ValueError(f"chapter window {windowSec}s must be more than twice its stride {strideSec}s")
    windows = []
    start = 0
    while True:
        last = start + window >= numSamples
        keepFrom = 0 if start == 0 else stride // FRAME_SAMPLES
        keepTo = None if last else (window - stride) // FRAME_SAMPLES
        windows.append((start, keepFrom, keepTo))
        if last:
            return windows, window
        start += step

def runWindows(clips):
    # log_probs [T, V] of each clip.  Clips of one batch have the same length, so nothing is padded.
    values = []
    for clip in clips:
        inputs = processor(clip, sampling_rate=16_000, return_tensors="pt")
        values.append(inputs['input_values'][0])
    with torch.no_grad():
        logits = model(input_values=torch.stack(values).to(device)).logits
    return [lp.cpu() for lp in torch.nn.functional.log_softmax(logits, dim=-1)]

def chapterLogProbs(sample, windowSec, strideSec):
    # The chapter's log_probs [1, T, V], built from the kept frames of the overlapping windows
    windows, window = chapterWindows(len(sample), windowSec, strideSec)
    clips = [sample[start:start + window] for start, _, _ in windows]
    outputs = []
    full = [i for i, c in enumerate(clips) if len(c) == window]
    short = [i for i, c in enumerate(clips) if len(c) != window]   # at most the last window
    byIndex = {}
    for b in range(0, len(full), BATCH):
        batch = full[b:b + BATCH]
        for i, lp in zip(batch, runWindows([clips[i] for i in batch])):
            byIndex[i] = lp
    for i in short:
        byIndex[i] = runWindows([clips[i]])[0]
    for i, (_, keepFrom, keepTo) in enumerate(windows):
        outputs.append(byIndex[i][keepFrom:keepTo])
    return torch.cat(outputs, dim=0).unsqueeze(0)

def alignChapter(request):
    sample = readAudio(request['audio'])
    log_probs = chapterLogProbs(sample, request.get('window', 20.0), request.get('stride', 2.0))
    # Each verse's tokens, prepared as qa_align.py prepares a verse's text, then all aligned at once
    verseTokens = [[vocab[c] for c in normalizeText(text) if c in vocab] for text in request['verses']]
    tokens = [t for vt in verseTokens for t in vt]
    verses = [[] for _ in verseTokens]
    if not tokens:
        return {"verses": verses}
    try:
        frame_alignment, scores = torchaudio.functional.forced_align(
            log_probs.to(alignDevice), torch.tensor([tokens]).to(alignDevice), blank=blank)
        spans = torchaudio.functional.merge_tokens(frame_alignment[0], scores[0], blank=blank)
        if len(spans) != len(tokens):
            raise RuntimeError(f"forced_align gave {len(spans)} spans for {len(tokens)} tokens")
    except RuntimeError as e:
        # e.g. more text than the audio has frames
        print(f"forced_align failed, chapter {request['audio']} has no alignment: {e}", file=sys.stderr)
        return {"verses": verses}
    n = 0
    for v, vt in enumerate(verseTokens):
        for span in spans[n:n + len(vt)]:
            verses[v].append({
                'char': id2char[span.token],
                'start': span.start * FRAME_SECONDS,
                'end': span.end * FRAME_SECONDS,
                'score': span.score
            })
        n += len(vt)
    return {"verses": verses}

for line in sys.stdin:
    result = alignChapter(json.loads(line))
    sys.stdout.write(json.dumps(result))
    sys.stdout.write("\n")
    sys.stdout.flush()
