# LatentSync 1.5 (ByteDance): re-syncs the MOUTH of an existing video to new audio. Study only (docs/LIPSYNC_STUDY.md).
# Build context: scripts/study-lipsync/. The weights are NOT in the image: they are fetched at launch (fetch.py) into /weights.
#
# CUDA 12.8 + PyTorch 2.7.1 (cu128) for the RTX 5060 cards (sm_120); the repository asks for torch 2.4.1+cu121, which has no sm_120 kernels.
# The code is the commit of 2025-03-19: the last one whose requirements, scripts and configs are those of 1.5 (the head of the repository is 1.6,
# which wants 18 GB; 1.5 runs in 8 GB).
FROM nvidia/cuda:12.8.1-cudnn-runtime-ubuntu22.04

# https://github.com/bytedance/LatentSync (Apache-2.0)
ARG LATENTSYNC_COMMIT=8fa65be74e385e41ba1408d8d33378c202b94dd8

ENV DEBIAN_FRONTEND=noninteractive PYTHONUNBUFFERED=1 PIP_NO_CACHE_DIR=1
RUN apt-get update && apt-get install -y --no-install-recommends \
        python3 python3-pip git ffmpeg libsndfile1 libgl1 libglib2.0-0 ca-certificates \
    && rm -rf /var/lib/apt/lists/* \
    && ln -sf /usr/bin/python3 /usr/local/bin/python

RUN pip install torch==2.7.1 torchvision==0.22.1 torchaudio==2.7.1 --index-url https://download.pytorch.org/whl/cu128

RUN git clone https://github.com/bytedance/LatentSync.git /opt/LatentSync \
    && cd /opt/LatentSync && git checkout "${LATENTSYNC_COMMIT}"

# their requirements without torch/torchvision (above), the CUDA 12.1 index line and gradio (the web UI is not used).
# mediapipe==0.10.11 is no longer on PyPI (the oldest left is 0.10.15): it only gives the face landmarks, so that is the one change (2026-12-09).
RUN cd /opt/LatentSync \
    && grep -v -E '^(torch|torchvision|gradio)==|^--extra-index-url' requirements.txt | sed -E 's/^mediapipe==.*/mediapipe==0.10.15/' > /tmp/req.txt \
    && pip install -r /tmp/req.txt \
    && chmod -R a+rwX /opt/LatentSync

COPY lib/fetchlib.py /opt/fetchlib.py
COPY latentsync/fetch.py /opt/fetch.py
COPY latentsync/entry.sh /opt/entry.sh
RUN chmod +x /opt/entry.sh
# the models that the code loads by name (the VAE) and the face detectors that torch.hub looks for are read from the weights folder
# fetch.py puts the VAE in the Hugging Face cache at /weights/hf (cache_dir), so that is the hub cache (not $HF_HOME/hub)
ENV WEIGHTS=/weights HF_HOME=/weights/hf HF_HUB_CACHE=/weights/hf TORCH_HOME=/weights/torch
WORKDIR /opt/LatentSync
# Not root; run.sh starts the container with the user's own --user, which takes precedence (the weights folder is theirs).
RUN useradd --create-home --uid 10001 app
USER app
ENTRYPOINT ["/opt/entry.sh"]
