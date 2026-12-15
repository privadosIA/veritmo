# LongCat-Video-Avatar 1.5 (Meituan), INT8 DiT, 8-step distilled: photo + audio -> singing video. Study only (docs/LIPSYNC_STUDY.md).
# Build context: scripts/study-lipsync/ (lib.sh does it). The weights are NOT in the image: they are fetched at launch (fetch.py) into /weights.
#
# CUDA 12.8 + PyTorch 2.7.1 (cu128): the wheels that carry kernels for the RTX 5060 / 5060 Ti (sm_120). The repository asks for torch 2.6.0+cu124,
# which has no sm_120 kernels: that is the one deliberate change from its requirements. flash-attn 2.7.4.post1 (the pinned one; the model has no
# fallback to plain attention) is compiled from source for sm_80 (runs on the 4070 too) and sm_120: slow, about 30-90 minutes and several GB of RAM
# (lower MAX_JOBS if the build runs out of memory).
FROM nvidia/cuda:12.8.1-cudnn-devel-ubuntu22.04

# https://github.com/meituan-longcat/LongCat-Video (MIT) at the commit this study was written against (2026-12-09).
ARG LONGCAT_COMMIT=58eb336edc5c8c63389838727e40b8c18434e54e
ARG MAX_JOBS=4

ENV DEBIAN_FRONTEND=noninteractive PYTHONUNBUFFERED=1 PIP_NO_CACHE_DIR=1
RUN apt-get update && apt-get install -y --no-install-recommends \
        python3 python3-pip python3-dev git ffmpeg libsndfile1 ninja-build build-essential ca-certificates \
    && rm -rf /var/lib/apt/lists/* \
    && ln -sf /usr/bin/python3 /usr/local/bin/python

RUN pip install torch==2.7.1 torchvision==0.22.1 torchaudio==2.7.1 --index-url https://download.pytorch.org/whl/cu128

RUN git clone https://github.com/meituan-longcat/LongCat-Video.git /opt/LongCat-Video \
    && cd /opt/LongCat-Video && git checkout "${LONGCAT_COMMIT}"

RUN pip install ninja psutil packaging wheel setuptools \
    && FLASH_ATTN_CUDA_ARCHS="80;120" MAX_JOBS="${MAX_JOBS}" pip install flash_attn==2.7.4.post1 --no-build-isolation

# (a constraints file keeps the torch of the first step: without it something in these requirements put torch 2.6.0 back, and flash-attn then
# failed with an undefined c10::Error symbol, 2026-12-09; the cause was sympy==1.13.1, torch 2.6's pin, which torch 2.7.1 (sympy>=1.13.3) cannot have)
# Their requirements minus what is installed above (torch, flash-attn) and minus the pip "libsndfile1" (the system library is installed by apt).
RUN cd /opt/LongCat-Video \
    && grep -v -E '^(torch|torchvision|torchaudio|flash[-_]attn)==' requirements.txt > /tmp/req.txt \
    && grep -v -E '^(libsndfile1|tritonserverclient|sympy)==' requirements_avatar.txt > /tmp/req-avatar.txt \
    && printf 'torch==2.7.1+cu128\ntorchvision==0.22.1+cu128\ntorchaudio==2.7.1+cu128\n' > /tmp/constraints.txt \
    && pip install -c /tmp/constraints.txt -r /tmp/req.txt -r /tmp/req-avatar.txt "huggingface_hub>=0.25,<1" \
    && chmod -R a+rwX /opt/LongCat-Video

COPY lib/fetchlib.py /opt/fetchlib.py
COPY longcat/fetch.py /opt/fetch.py
COPY longcat/entry.sh /opt/entry.sh
RUN chmod +x /opt/entry.sh
# run.sh starts it with the host uid, which has no passwd entry: torch inductor asks getpass.getuser(), which reads USER first
ENV WEIGHTS=/weights HF_HOME=/tmp/hf USER=app TORCHINDUCTOR_CACHE_DIR=/tmp/inductor
WORKDIR /opt/LongCat-Video
# Not root; run.sh starts the container with the user's own --user, which takes precedence (the weights folder is theirs).
RUN useradd --create-home --uid 10001 app
USER app
ENTRYPOINT ["/opt/entry.sh"]
