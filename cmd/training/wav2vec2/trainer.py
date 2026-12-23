import os
os.environ["PYTORCH_ENABLE_MPS_FALLBACK"] = "1"
import time
import json
import torch
import torch.nn as nn
from torch.utils.data import DataLoader
import logging
# from train_adapter
import sys
import transformers
from transformers import Wav2Vec2FeatureExtractor
from transformers import Wav2Vec2Processor
from transformers import Wav2Vec2ForCTC
from tokenizer import createTokenizer
from sqlite_utility import *
from data_preparation import *
from dataset import *
from debug import *
from model import getWav2Vec2ForCTCModel
from validation import prepareValidationSet, runValidation, inGroup
from checkpoint import CheckpointManager
from early_stop import EarlyStopper, LRPlan, COOLDOWN, STOP
sys.path.insert(0, os.path.abspath(os.path.join(os.environ['GOPROJ'], 'logger')))
from error_handler import setup_error_handler
sys.path.insert(0, os.path.join(os.environ['GOPROJ'], 'utility', 'cpu_limit'))
from cpu_limit import limitThreads

#
# https://docs.pytorch.org/tutorials/beginner/introyt/trainingyt.html
#

setup_error_handler()
limitThreads()
logging.basicConfig(level=logging.INFO)
logger = logging.getLogger(__name__)

# A NaN loss or gradient on every batch means the weights or the device's arithmetic have gone bad,
# and training will not recover; stop instead of skipping batches for hours.  On a 2026-11-21 Mac
# (MPS) run of P2LBEBTI every step from step 410 of epoch 1 had a NaN gradient norm.
MAX_SKIPPED_STEPS = 10

def clearDeviceCache():
    if torch.cuda.is_available():
        torch.cuda.empty_cache()
    elif torch.backends.mps.is_available():
        torch.mps.empty_cache()

def updatesPerEpoch(numBatches, gradAccum):
    """Each update uses gradAccum batches; the last update of an epoch uses what is left."""
    return -(-numBatches // gradAccum)

class ManualLayerNorm(nn.Module):
    """The same layer norm as nn.LayerNorm, written with basic operations so that its backward pass
    does not use the fused layer-norm kernel.  It keeps the original weight and bias, so the saved
    model is unchanged."""
    def __init__(self, layerNorm):
        super().__init__()
        self.weight = layerNorm.weight
        self.bias = layerNorm.bias
        self.eps = layerNorm.eps
    def forward(self, x):
        mean = x.mean(-1, keepdim=True)
        var = (x - mean).pow(2).mean(-1, keepdim=True)
        return (x - mean) * torch.rsqrt(var + self.eps) * self.weight + self.bias

def avoidMPSLayerNormNaN(model):
    """On MPS (torch 2.11, macOS 27), the fused layer-norm backward of wav2vec2's feature_projection
    sometimes returns NaN for its weight or bias gradient although its input and incoming gradient are
    finite: in about a third of P2LBEBTI's batches on 2026-11-22, which stopped Mac training at its
    first update.  It is the one layer norm whose input, from the frozen feature encoder, needs no
    gradient.  The failure did not happen with the layer norm alone, only inside the model, and
    ManualLayerNorm had none in 80 batches.  clip_grad_norm_ then spreads the NaN to every gradient."""
    projection = model.wav2vec2.feature_projection
    projection.layer_norm = ManualLayerNorm(projection.layer_norm)

def train_wav2vec2(model, dataset, lr_plan, num_epochs=3, lr=5e-5,
                     max_grad_norm=1.0, log_steps=50, use_bf16=False, on_epoch_end=None, grad_accum=1):
    """
    Train Wav2Vec2 Model with PyTorch
    Args:
        model: Wav2Vec2 model
        dataset: Your custom dataset that returns padded batches as dicts
        lr_plan: LRPlan giving the learning rate multiplier of each update; its totalSteps
            must be num_epochs * updatesPerEpoch(len(dataset), grad_accum).  on_epoch_end may
            start its cool-down.
        num_epochs: The most epochs to train
        on_epoch_end: Called as on_epoch_end(epoch, global_step, avg_epoch_loss) after each epoch;
            training stops when it returns True
        lr: Learning rate
        max_grad_norm: Max gradient norm for clipping
        log_steps: Steps between logging
        use_bf16: Run the forward pass under bf16 autocast (CUDA only, no GradScaler needed)
        grad_accum: Batches whose gradients are added together before each update.  With 2,
            batch_mb 2 trains like batch_mb 4 with about half the memory.  Steps in the log
            count batches; global_step, the learning rate plan and logging count updates.
    """
    dataloader = DataLoader(dataset, batch_size=None, shuffle=True)

    optimizer = torch.optim.AdamW(model.parameters(), lr=lr)
    scheduler = torch.optim.lr_scheduler.LambdaLR(optimizer, lr_plan)

    model.train()
    global_step = 0
    total_loss = 0
    epochLosses = []
    skippedInARow = 0

    def skipStep(epoch, step, reason, dropPending):
        # A skipped step skips the logging steps' cache clearing too, so free this step's memory
        # here; without it, MPS memory grew past its limit after 31 skipped steps.  dropPending
        # also throws away the gradients added for this update; a NaN loss keeps them, since
        # that batch added nothing.
        nonlocal skippedInARow
        logger.warning(f"Skipping step {epoch + 1}/{step}: {reason}")
        if dropPending:
            optimizer.zero_grad()
        clearDeviceCache()
        skippedInARow += 1
        if skippedInARow >= MAX_SKIPPED_STEPS:
            raise RuntimeError(f"Training stopped at step {epoch + 1}/{step}: {skippedInARow} steps "
                               f"in a row were skipped for a NaN or infinite loss or gradient")

    for epoch in range(num_epochs):
        logger.info(f"Starting epoch {epoch + 1}/{num_epochs}")
        model.train()   # validation in on_epoch_end leaves the model in eval mode
        epoch_loss = 0

        numBatches = len(dataloader)
        pending = 0          # batches whose gradients have been added since the last update
        pendingLoss = 0.0
        for step, batch in enumerate(dataloader):
            batch = {k: v.to(model.device) for k, v in batch.items()}
            # bf16 autocast covers the forward pass only. The model computes its CTC loss
            # in float32 regardless, and weights, gradients and optimizer state stay float32.
            with torch.autocast(device_type=model.device.type, dtype=torch.bfloat16, enabled=use_bf16):
                outputs = model(**batch)
            loss = outputs.loss
            del outputs   # the logits are not needed after the loss
            lastInUpdate = (step + 1) % grad_accum == 0 or step == numBatches - 1
            if not torch.isfinite(loss):
                # Only this batch is dropped; the batches already added still make an update.
                reason = f"loss is {loss.item()}"
                batch = None
                del loss
                skipStep(epoch, step, reason, dropPending=False)
                if not (lastInUpdate and pending > 0):
                    continue
            else:
                # Each batch's loss is a mean, so dividing by grad_accum makes the added
                # gradients the gradient of the mean loss over the update's batches.
                (loss / grad_accum).backward()
                pending += 1
                pendingLoss += loss.item()
                epoch_loss += loss.item()
                if not lastInUpdate:
                    del loss
                    continue
            if pending < grad_accum:
                # A short update (end of epoch, or a dropped batch): scale its gradients back
                # to the mean over the batches it has.
                for p in model.parameters():
                    if p.grad is not None:
                        p.grad.mul_(grad_accum / pending)
            gradNorm = torch.nn.utils.clip_grad_norm_(model.parameters(), max_grad_norm)
            if not torch.isfinite(gradNorm):
                reason = f"gradient norm is {gradNorm.item()}"
                batch = None
                del gradNorm
                pending, pendingLoss = 0, 0.0
                skipStep(epoch, step, reason, dropPending=True)
                continue
            skippedInARow = 0
            optimizer.step()
            scheduler.step()
            optimizer.zero_grad()
            updateLoss = pendingLoss / pending
            pending, pendingLoss = 0, 0.0
            total_loss += updateLoss
            global_step += 1
            if global_step % log_steps == 0:
                step_label = f"Step {epoch + 1}/{step}"
                avg_loss = total_loss / global_step
                current_lr = scheduler.get_last_lr()[0]
                logger.info(
                    f"{step_label}: Loss = {updateLoss:.4f}, "
                    f"Avg Loss = {avg_loss:.4f}, LR = {current_lr:.2e}"
                )
                #memoryStatistics(logger, step_label)
                #modelMemoryStatistics(logger, model, step_label)
                clearDeviceCache()
        avg_epoch_loss = epoch_loss / len(dataloader)
        epochLosses.append(round(avg_epoch_loss, 4))
        logger.info(f"Epoch {epoch + 1} completed. Average loss: {avg_epoch_loss:.4f}")
        if on_epoch_end is not None and on_epoch_end(epoch + 1, global_step, avg_epoch_loss):
            break

    logger.info("Training completed!")
    return model, epochLosses


# Community conversions can change; pin the tested revision.
PINNED_REVISIONS = {
    "aadel4/omniASR-W2V-300M": "5dabd8d0f1c5c3aa6fb3e0a7dfd613f49104a364",
    "aadel4/omniASR-W2V-1B":   "dad3de98e71b105a2906ac8a80ad67e191ff0550",
    "facebook/mms-300m":       "4ee317ce793c53dbc041fc4376c7558292dd38dc",
    "facebook/mms-1b":         "0d2f7adb9903d98894d70ae11f7fbdfc8cb71a69",
}

if len(sys.argv) < 14:
    usage = """Usage: python train_adapter.py {iso639-3} {databasePath} {audioDirectory} {modelBase}
                    {sampleType} {batchMB} {numEpochs} {learningRage} {warmupPct} {gradNormMax} {minAudioSec}
                    {useBF16} {loggingSteps} [{gradAccum} [{outputDir}]]"""
    print(usage, file=sys.stderr)
    sys.exit(1)
targetLang = sys.argv[1]
databasePath = sys.argv[2]
audioDirectory = sys.argv[3].strip("'")
modelBase = sys.argv[4]
sampleType = sys.argv[5]
batchSizeMB = int(sys.argv[6])
numEpochs = int(sys.argv[7])
learningRate = float(sys.argv[8])
warmupPct = float(sys.argv[9])
gradNormMax = float(sys.argv[10])
minAudioSec = float(sys.argv[11])
useBF16Arg = sys.argv[12].lower()
loggingSteps = int(sys.argv[13])
gradAccum = max(1, int(sys.argv[14])) if len(sys.argv) > 14 else 1
outputDirArg = sys.argv[15] if len(sys.argv) > 15 else ""   # the dataset's model folder, from Go

print("ModelBase", modelBase, "SampleType", sampleType, "BatchSizeMB", batchSizeMB, "NumEpochs", numEpochs, "learningRate", learningRate,
    "warmupPct", warmupPct, "gradNormMax", gradNormMax, "minAudioSec", minAudioSec, "useBF16", useBF16Arg, "gradAccum", gradAccum)

startTime = time.strftime("%Y-%m-%d %H:%M:%S")
torch.manual_seed(42)

database = SqliteUtility(databasePath)
tokenizer = createTokenizer(database, targetLang)

featureExtractor = Wav2Vec2FeatureExtractor(
    feature_size=1,
    sampling_rate=16000,
    padding_value=0.0,
    do_normalize=True,
    return_attention_mask=True
)

processor = Wav2Vec2Processor(
    feature_extractor=featureExtractor,
    tokenizer=tokenizer
)

sampleDB = dataPreparation(database, databasePath, audioDirectory, sampleType, processor, batchSizeMB, minAudioSec)
validationSet = prepareValidationSet(database, audioDirectory, sampleType, processor, minAudioSec)
database.close()

ADAPTER_BASE = "facebook/mms-1b-all"
isAdapter = modelBase == ADAPTER_BASE

if modelBase == "wav2vec2ctc":
    model = getWav2Vec2ForCTCModel(processor)
else:
    model = Wav2Vec2ForCTC.from_pretrained(
        modelBase,
        revision=PINNED_REVISIONS.get(modelBase),
        vocab_size=len(processor.tokenizer),
        pad_token_id=processor.tokenizer.pad_token_id,
        ignore_mismatched_sizes=isAdapter,   # mms-1b-all's own output layer is replaced by ours
        ctc_loss_reduction="mean",    # the model's default is "sum"
        ctc_zero_infinity=True,
#        mask_time_prob=0.05,          # default 0.075
#        mask_time_length=4,           # default 10 frames (200 ms)
#        mask_time_min_masks=0,        # default 2
    )
    if sampleType == "word":
        model.config.mask_time_prob = 0.05
        model.config.mask_time_length = 4
        model.config.mask_time_min_masks = 0
    if isAdapter:
        model.init_adapter_layers()
        model.freeze_base_model()
        for param in model._get_adapters().values():
            param.requires_grad = True
    else:
        model.freeze_feature_encoder()

if torch.cuda.is_available():
    device = torch.device("cuda")
elif torch.backends.mps.is_available():
    device = torch.device("mps")
else:
    device = torch.device("cpu")
print("device", device)
if device.type == "mps":
    avoidMPSLayerNormNaN(model)
    print("feature_projection.layer_norm computed without the fused MPS kernel")
model.to(device)

useBF16 = (useBF16Arg == "true" and device.type == "cuda" and torch.cuda.is_bf16_supported())

dataset = MyDataset(sampleDB)
epochUpdates = updatesPerEpoch(len(dataset), gradAccum)
warmupSteps = int(epochUpdates * numEpochs * warmupPct / 100.0)
print("warmupSteps", warmupSteps)

modelName = modelBase.replace("/", "-")
outputDir = outputDirArg or os.path.join(os.getenv('FCBH_DATASET_DB'), modelName, targetLang)
checkpoints = CheckpointManager(modelName, targetLang, processor, isAdapter)
stopper = EarlyStopper(numEpochs)
lrPlan = LRPlan(warmupSteps, epochUpdates * numEpochs)
hasValidation = validationSet is not None and any(inGroup(s, "all") for s in validationSet)   # the stop needs pruned samples
epochResults = []
lastEpoch = 0

def onEpochEnd(epoch, globalStep, avgLoss):
    """Validates, decides whether to stop, and saves this epoch's model.  Without a validation set
    every epoch runs, and the last one is published."""
    global lastEpoch
    lastEpoch = epoch
    stop = False
    record = {"epoch": epoch, "updates": globalStep, "loss": round(avgLoss, 4)}
    if hasValidation:
        result = runValidation(model, processor, validationSet, batchSizeMB, useBF16)
        decision = stopper.update(epoch, globalStep, result)
        stop = decision == STOP
        if decision == COOLDOWN:
            lrPlan.startCooldown(globalStep, globalStep + (stopper.cooldownEnd - epoch) * epochUpdates)
            logger.info(f"Epoch {epoch}: CER has leveled off; cutting the learning rate to zero "
                        f"by epoch {stopper.cooldownEnd}")
        record["validation"] = result
        logger.info(f"Epoch {epoch} validation: " + ", ".join(
            f"{g} CER {r['cer']} ({r['num_samples']} samples, {r['empty_fraction']} empty)" for g, r in result.items()))
    epochResults.append(record)
    checkpoints.save(model, epoch, keepEpochs=[stopper.bestEpoch, epoch])
    if stop:
        logger.info(f"Stopping after epoch {epoch}: {stopper.reason}")
    return stop

trainedModel, epochLosses = train_wav2vec2(
        model,
        dataset,
        lrPlan,
        num_epochs = numEpochs,
        lr = learningRate,
        max_grad_norm = gradNormMax,
        log_steps = loggingSteps,
        use_bf16 = useBF16,
        on_epoch_end = onEpochEnd,
        grad_accum = gradAccum
)
numSamples = countSamples(sampleDB)
numTensors = len(dataset)
sampleDB.close()
logger.info("Training completed!")
os.makedirs(outputDir, exist_ok=True)
publishEpoch = stopper.bestEpoch if hasValidation else lastEpoch
info = {
    "model_base": modelBase,
    "base_revision": PINNED_REVISIONS.get(modelBase) or "main",
    "sample_type": sampleType,
    "bf16": useBF16,
#    "image_version": os.environ.get("ARTI_IMAGE_VERSION", "unknown"),
    "torch": torch.__version__,
    "transformers": transformers.__version__,
    "num_samples": numSamples,                  # after pruning
    "num_batches": numTensors,
    "grad_accum": gradAccum,                    # batches per update
    "epoch_losses": epochLosses,                # average loss per epoch
    "max_epochs": numEpochs,
    "epochs_run": lastEpoch,
    "published_epoch": None if stopper.failed else publishEpoch,
    "hit_max_epochs": lastEpoch >= numEpochs and not stopper.failed,
    "stop_reason": stopper.reason,
    "early_stop": stopper.settings() if hasValidation else None,
    "epochs": epochResults,                     # loss and validation CER of each epoch
    "started": startTime, "finished": time.strftime("%Y-%m-%d %H:%M:%S"),
}
with open(os.path.join(outputDir, "training_info.json"), "w") as f:
    json.dump(info, f, indent=2)
if stopper.failed:
    # No model is published, so VerifyTrained in Go also fails if this exit status is missed.
    checkpoints.cleanup()
    print("Training failed: " + stopper.reason, file=sys.stderr, flush=True)
    sys.exit(1)
checkpoints.publish(publishEpoch, outputDir)
checkpoints.cleanup()
logger.info(f"Model and processor of epoch {publishEpoch} saved to {outputDir}")


