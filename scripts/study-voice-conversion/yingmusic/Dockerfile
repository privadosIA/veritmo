# YingMusic-SVC (GiantAILab): zero-shot singing voice conversion, FOR LISTENING COMPARISON ONLY, never ported and never part of the product
# (docs/VOICE_CONVERSION_STUDY.md, 1.3: it says it is built on Seed-VC, GPL-3.0; the weights are CC BY-NC 4.0). Its code is fetched here at build time
# and never copied into the repository. Build context: scripts/study-voice-conversion/.
#
# CUDA 12.8 + PyTorch 2.7.1 (cu128) for the RTX 5060 cards: its requirements pin torch 2.4.0 (and a nightly cu126), which has no sm_120 kernels. That, and
# dropping what only the web UI, the training or the real-time GUI use, are the changes made to them.
FROM nvidia/cuda:12.8.1-cudnn-runtime-ubuntu22.04

# https://github.com/GiantAILab/YingMusic-SVC (MIT as its README says) at the latest commit of main on 2026-12-20.
ARG YING_COMMIT=4974a80c6044c4557059548409379f6365129f88

ENV DEBIAN_FRONTEND=noninteractive PYTHONUNBUFFERED=1 PIP_NO_CACHE_DIR=1
RUN apt-get update && apt-get install -y --no-install-recommends \
        python3 python3-pip python3-dev git ffmpeg libsndfile1 build-essential ca-certificates \
    && rm -rf /var/lib/apt/lists/* \
    && ln -sf /usr/bin/python3 /usr/local/bin/python

RUN pip install torch==2.7.1 torchvision==0.22.1 torchaudio==2.7.1 --index-url https://download.pytorch.org/whl/cu128

RUN git clone https://github.com/GiantAILab/YingMusic-SVC.git /opt/YingMusic-SVC \
    && cd /opt/YingMusic-SVC && git checkout "${YING_COMMIT}" \
    && chmod -R a+rwX /opt/YingMusic-SVC   # the container runs as the host user and links the weights into it

RUN cd /opt/YingMusic-SVC && grep -v -E '^(torch|torchvision|torchaudio)|^(gradio|FreeSimpleGUI|sounddevice|wandb)' requirements.txt > /tmp/req.txt \
    && pip install -r /tmp/req.txt

COPY fetchlib.py /opt/fetchlib.py
COPY yingmusic/fetch.py yingmusic/entry.sh /opt/
RUN chmod +x /opt/entry.sh
ENV PYTHONPATH=/opt
ENTRYPOINT ["/opt/entry.sh"]
