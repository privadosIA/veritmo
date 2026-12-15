# Wan 2.2 S2V 14B (Alibaba): photo + audio -> "cinematic" video, trained on speech and singing. Study only (docs/LIPSYNC_STUDY.md).
# Build context: scripts/study-lipsync/. The weights (about 48 GB) are NOT in the image: they are fetched at launch (fetch.py) into /weights.
#
# CUDA 12.8 + PyTorch 2.7.1 (cu128) for the RTX 5060 cards (sm_120). flash-attn is not installed: Wan falls back to PyTorch's own attention when
# it is missing (wan/modules/attention.py), which is slower but needs no hour of compiling.
FROM nvidia/cuda:12.8.1-cudnn-runtime-ubuntu22.04

# https://github.com/Wan-Video/Wan2.2 (Apache-2.0) at the commit this study was written against (2026-12-09).
ARG WAN_COMMIT=1ea34ff48f87168174e12956e200b1d908b1c5ff

ENV DEBIAN_FRONTEND=noninteractive PYTHONUNBUFFERED=1 PIP_NO_CACHE_DIR=1
RUN apt-get update && apt-get install -y --no-install-recommends \
        python3 python3-pip git ffmpeg libsndfile1 libgl1 libglib2.0-0 ca-certificates \
    && rm -rf /var/lib/apt/lists/* \
    && ln -sf /usr/bin/python3 /usr/local/bin/python

RUN pip install torch==2.7.1 torchvision==0.22.1 torchaudio==2.7.1 --index-url https://download.pytorch.org/whl/cu128

RUN git clone https://github.com/Wan-Video/Wan2.2.git /opt/Wan2.2 \
    && cd /opt/Wan2.2 && git checkout "${WAN_COMMIT}"

# requirements.txt without torch and flash_attn (above / not wanted), plus what the S2V code imports (librosa, decord, soundfile; einops and peft
# are imported by wan/ but are missing from its requirements.txt: found on the first run, 2026-12-09). The TTS
# requirements (requirements_s2v.txt: CosyVoice and friends) are not installed: the study feeds a real vocal stem, --enable_tts is not used.
RUN cd /opt/Wan2.2 \
    && grep -v -i -E '^(torch|torchvision|torchaudio|flash_attn)' requirements.txt > /tmp/req.txt \
    && pip install -r /tmp/req.txt librosa decord soundfile einops peft "huggingface_hub>=0.25,<1" \
    && chmod -R a+rwX /opt/Wan2.2

COPY lib/fetchlib.py /opt/fetchlib.py
COPY wan-s2v/fetch.py /opt/fetch.py
COPY wan-s2v/entry.sh /opt/entry.sh
RUN chmod +x /opt/entry.sh
ENV WEIGHTS=/weights HF_HOME=/tmp/hf
WORKDIR /opt/Wan2.2
# Not root; run.sh starts the container with the user's own --user, which takes precedence (the weights folder is theirs).
RUN useradd --create-home --uid 10001 app
USER app
ENTRYPOINT ["/opt/entry.sh"]
