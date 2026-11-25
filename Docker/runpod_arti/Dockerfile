# check=skip=UndefinedVar
# ---- Stage 1: build the Go binary ----
FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -o /app/runpod_arti ./Docker/runpod_arti

# ---- Stage 2: runtime with Python for the RunPod handler ----
FROM python:3.11-slim
ARG BASE=/workspace
WORKDIR /app

# Install curl (needed to fetch the Miniforge installer)
RUN apt-get update && apt-get install -y --no-install-recommends curl && \
    rm -rf /var/lib/apt/lists/*

# Install Miniforge
RUN curl -L -o /tmp/miniforge.sh \
    https://github.com/conda-forge/miniforge/releases/latest/download/Miniforge3-Linux-x86_64.sh && \
    bash /tmp/miniforge.sh -b -p ${BASE}/miniforge3 && \
    rm /tmp/miniforge.sh

# Install runpod and huggingface_hub (for pre-downloading model weights) into the base environment
RUN ${BASE}/miniforge3/bin/pip install --no-cache-dir runpod "huggingface_hub[cli]"

# Install base executables into the base environment (no activation needed)
RUN ${BASE}/miniforge3/bin/conda install -y -n base -c conda-forge "ffmpeg<9" sox sqlite && \
    ${BASE}/miniforge3/bin/conda clean -afy
ENV PATH=${BASE}/miniforge3/bin/:$PATH

# Pre-download facebook/mms-1b-all into a shared HF cache under conda base so that
# both the mms_adapter and mms_asr environments load it from disk with no network
# access at runtime (HF_HOME is a plain env var, honored regardless of which conda
# env's python process is running).
ENV HF_HOME=${BASE}/miniforge3/hf_cache
# Fetch only the base model (model.safetensors, ~3.9GB): skip the .bin duplicate of
# every weight (transformers prefers safetensors) and skip all 1198 per-language
# adapter.* files (~10.7GB) since adapters are not baked into this image.
RUN ${BASE}/miniforge3/bin/hf download facebook/mms-1b-all \
    --exclude "*.bin" --exclude "adapter.*" --exclude "vocabs/*"
RUN ${BASE}/miniforge3/bin/hf download aadel4/omniASR-W2V-300M \
    --revision 5dabd8d0f1c5c3aa6fb3e0a7dfd613f49104a364
RUN ${BASE}/miniforge3/bin/hf download aadel4/omniASR-W2V-1B \
    --revision dad3de98e71b105a2906ac8a80ad67e191ff0550
RUN ${BASE}/miniforge3/bin/hf download facebook/mms-300m \
    --revision 4ee317ce793c53dbc041fc4376c7558292dd38dc
RUN ${BASE}/miniforge3/bin/hf download facebook/mms-1b \
    --revision 0d2f7adb9903d98894d70ae11f7fbdfc8cb71a69

# Create and populate the mms_fa environment
#ARG MMS_FA=${BASE}/miniforge3/envs/mms_fa/bin
#RUN ${BASE}/miniforge3/bin/conda create -y -n mms_fa python=3.11
#RUN ${MMS_FA}/pip install --no-cache-dir --retries 5 --timeout 360 torch torchaudio \
#    --index-url https://download.pytorch.org/whl/cu128
#RUN ${MMS_FA}/pip install --no-cache-dir --retries 5 --timeout 360 torchcodec \
#    --index-url https://download.pytorch.org/whl/cu128
#RUN ${BASE}/miniforge3/bin/conda install -y -n mms_fa -c conda-forge pysoundfile "ffmpeg<9" ffmpeg-python sox && \
#    ${MMS_FA}/pip install --no-cache-dir sox && \
#    ${MMS_FA}/pip install --no-cache-dir uroman && \
#    cp ${MMS_FA}/uroman ${MMS_FA}/uroman.pl && \
#    ${MMS_FA}/pip cache purge && \
#    ${BASE}/miniforge3/bin/conda clean -afy
#RUN ${MMS_FA}/pip install --no-cache-dir nvidia-npp-cu12
#ENV LD_LIBRARY_PATH=${BASE}/miniforge3/envs/mms_fa/lib/python3.11/site-packages/nvidia/npp/lib:$LD_LIBRARY_PATH

# Create and populate the mms_adapter environment
ARG MMS_ADAPTER=${BASE}/miniforge3/envs/mms_adapter/bin
RUN ${BASE}/miniforge3/bin/conda create -y -n mms_adapter python=3.11
RUN ${BASE}/miniforge3/bin/conda install -y -n mms_adapter -c conda-forge pysoundfile "ffmpeg<9" ffmpeg-python sox
# The pinned versions shared with the Mac (see requirements.txt).  The CUDA 12.8 index is an extra
# index, so torch, torchaudio and torchcodec come as their +cu128 builds, and everything else
# (transformers, psutil, sox, uroman, nvidia-npp-cu12 ...) from PyPI.
COPY Docker/runpod_arti/requirements.txt /tmp/requirements.txt
RUN ${MMS_ADAPTER}/pip install --no-cache-dir --retries 5 --timeout 360 -r /tmp/requirements.txt \
    --extra-index-url https://download.pytorch.org/whl/cu128
RUN ${MMS_ADAPTER}/pip check
# torchcodec's CUDA build loads NVIDIA's NPP libraries, so their path must be set before it is imported.
ENV LD_LIBRARY_PATH=${BASE}/miniforge3/envs/mms_adapter/lib/python3.11/site-packages/nvidia/npp/lib:$LD_LIBRARY_PATH
RUN ${MMS_ADAPTER}/python -c "import torch, torchaudio, torchcodec, transformers, soundfile; \
    print(torch.__version__, transformers.__version__); assert torch.version.cuda, 'torch is not a CUDA build'"
RUN cp ${MMS_ADAPTER}/uroman ${MMS_ADAPTER}/uroman.pl
RUN ${MMS_ADAPTER}/python -c "import torch; \
    torch.hub.download_url_to_file('https://dl.fbaipublicfiles.com/mms/torchaudio/ctc_alignment_mling_uroman/model.pt', \
    '/tmp/ctc_alignment_mling_uroman_model.pt')"

# Create and populated the mms_asr environment
#ARG MMS_ASR=${BASE}/miniforge3/envs/mms_asr/bin
#RUN ${BASE}/miniforge3/bin/conda create -y -n mms_asr python=3.11
#RUN ${BASE}/miniforge3/bin/conda install -y -n mms_asr -c conda-forge pysoundfile "ffmpeg<9" ffmpeg-python sox
#RUN ${MMS_ASR}/pip install --no-cache-dir "numpy >=2,<3"
#RUN ${MMS_ASR}/pip install --no-cache-dir --retries 5 --timeout 360 torch torchaudio \
#    --index-url https://download.pytorch.org/whl/cu128
#RUN ${MMS_ASR}/pip install --no-cache-dir --retries 5 --timeout 360 torchcodec \
#    --index-url https://download.pytorch.org/whl/cu128
#RUN ${MMS_ASR}/pip install --no-cache-dir accelerate
#RUN ${MMS_ASR}/pip install --no-cache-dir datasets
#RUN ${MMS_ASR}/pip install --no-cache-dir transformers
#RUN ${MMS_ASR}/pip install --no-cache-dir soundfile
#RUN ${MMS_ASR}/pip install --no-cache-dir librosa
#RUN ${MMS_ASR}/pip install --no-cache-dir uroman
#RUN ${MMS_ASR}/pip check
#RUN cp ${MMS_ASR}/uroman ${MMS_FA}/uroman.pl
# These two needed by decoder
#RUN ${MMS_ASR}/pip install --no-cache-dir nltk "pygtrie>=2.1,<3" "hypothesis>=6.14,<7"
# pyctcdecode 0.5.0 (latest) declares numpy<2, but only uses APIs NumPy 2 still has.
# --no-deps stops it downgrading NumPy, which breaks pyarrow (datasets).
#RUN ${MMS_ASR}/pip install --no-cache-dir --no-deps pyctcdecode
# Fail the build, not a RunPod job, if the environment can't import its key packages
#RUN ${MMS_ASR}/python -c "import numpy, pyarrow, datasets, transformers, torchaudio, pyctcdecode; \
#    assert numpy.__version__.startswith('2'), numpy.__version__"

# Pre-download the MMS_FA model weights so the container never fetches them
# over the network at runtime.
ENV TORCH_HOME=${BASE}/torch_cache
RUN ${MMS_ADAPTER}/python -c "from torchaudio.pipelines import MMS_FA as bundle; bundle.get_model(with_star=False)"

# Data ENVs
ENV FCBH_DATASET_DB=${BASE}/data
ENV FCBH_DATASET_FILES=${BASE}/data/download
ENV FCBH_DATASET_TMP=${BASE}/data/tmp
# Conda ENVs
#ENV FCBH_MMS_ASR_PYTHON=${BASE}/miniforge3/envs/mms_asr/bin/python
#ENV FCBH_MMS_FA_PYTHON=${BASE}/miniforge3/envs/mms_fa/bin/python
ENV FCBH_MMS_ADAPTER_PYTHON=${BASE}/miniforge3/envs/mms_adapter/bin/python
#ENV FCBH_UROMAN_EXE=${BASE}/miniforge3/envs/mms_fa/bin/uroman.pl
ENV FCBH_UROMAN_EXE=${BASE}/miniforge3/envs/mms_adapter/bin/uroman.pl
# Logging
ENV FCBH_DATASET_LOG_FILE=${BASE}/arti.log
ENV FCBH_DATASET_LOG_LEVEL=DEBUG
# Cuda
ENV PYTORCH_CUDA_ALLOC_CONF=expandable_segments:True
# Buckets
ENV FCBH_DATASET_IN_BUCKET=arti-input
ENV FCBH_DATASET_IO_BUCKET=arti-output
ENV FCBH_MODELS_BUCKET=arti-models
RUN mkdir -p "$FCBH_DATASET_DB" "$FCBH_DATASET_FILES" "$FCBH_DATASET_TMP"

# Copy over python code
ENV GOPROJ=/app/arti
COPY --from=build /src ${GOPROJ}
RUN find ${GOPROJ} -name "*.go" -delete

COPY --from=build /app/runpod_arti /app/runpod_arti
COPY Docker/runpod_arti/handler.py /app/handler.py
CMD ["python", "-u", "/app/handler.py"]