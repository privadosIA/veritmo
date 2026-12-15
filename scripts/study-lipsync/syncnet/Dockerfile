# SyncNet (Chung & Zisserman) scoring of lip sync: LSE-C (confidence, higher is better) and LSE-D (distance, lower is better) of any output video.
# Study only (docs/LIPSYNC_STUDY.md). Build context: scripts/study-lipsync/. The weights (about 145 MB) are NOT in the image: fetched at launch.
#
# This is the reference implementation the LSE numbers of the literature come from (the same network LatentSync's own evaluation wraps).
# CUDA 12.8 + PyTorch 2.7.1 (cu128) so it also runs on the RTX 5060 cards; it runs on the CPU too.
FROM nvidia/cuda:12.8.1-cudnn-runtime-ubuntu22.04

# https://github.com/joonson/syncnet_python (MIT)
ARG SYNCNET_COMMIT=907c0b579c2e2d83f0eae1b2ac9e720cde4e5623

ENV DEBIAN_FRONTEND=noninteractive PYTHONUNBUFFERED=1 PIP_NO_CACHE_DIR=1
RUN apt-get update && apt-get install -y --no-install-recommends \
        python3 python3-pip git ffmpeg libsndfile1 libgl1 libglib2.0-0 ca-certificates \
    && rm -rf /var/lib/apt/lists/* \
    && ln -sf /usr/bin/python3 /usr/local/bin/python

RUN pip install torch==2.7.1 torchvision==0.22.1 torchaudio==2.7.1 --index-url https://download.pytorch.org/whl/cu128

RUN git clone https://github.com/joonson/syncnet_python.git /opt/syncnet \
    && cd /opt/syncnet && git checkout "${SYNCNET_COMMIT}"

# the dependencies of its environment.yml that are pip packages, as it pins them
RUN pip install scenedetect==0.6.7.1 opencv-contrib-python==4.13.0.92 python_speech_features==0.6 scipy tqdm "huggingface_hub>=0.25,<1" \
    && chmod -R a+rwX /opt/syncnet

COPY lib/fetchlib.py /opt/fetchlib.py
COPY syncnet/fetch.py /opt/fetch.py
COPY syncnet/entry.sh /opt/entry.sh
RUN chmod +x /opt/entry.sh
# torch 2.6+ loads checkpoints with weights_only=True; SyncNet's own file is an old pickle of tensors
ENV WEIGHTS=/weights HF_HOME=/tmp/hf TORCH_FORCE_NO_WEIGHTS_ONLY_LOAD=1
WORKDIR /opt/syncnet
# Not root; run.sh starts the container with the user's own --user, which takes precedence (the weights folder is theirs).
RUN useradd --create-home --uid 10001 app
USER app
ENTRYPOINT ["/opt/entry.sh"]
