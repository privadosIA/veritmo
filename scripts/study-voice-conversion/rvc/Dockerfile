# RVC (Retrieval-based Voice Conversion): inference (infer/cli.py) and training (train/*), one image for both. Study only (docs/VOICE_CONVERSION_STUDY.md).
# Build context: scripts/study-voice-conversion/ (lib.sh does it). The base files are NOT in the image: fetch.py puts them in /weights.
#
# CUDA 12.8 + PyTorch 2.7.1 (cu128), the pair its own requirements file names for CUDA 12.8 (Python 3.12 there; Ubuntu 24.04's is 3.12).
FROM nvidia/cuda:12.8.1-cudnn-runtime-ubuntu24.04

# https://github.com/RVC-Project/Retrieval-based-Voice-Conversion-WebUI (MIT) at the latest commit of main on 2026-12-20.
ARG RVC_COMMIT=81eed5e8f68b6bed1789f682fe78cdd324495afc

ENV DEBIAN_FRONTEND=noninteractive PYTHONUNBUFFERED=1 PIP_NO_CACHE_DIR=1
RUN apt-get update && apt-get install -y --no-install-recommends \
        python3 python3-venv python3-dev git ffmpeg libsndfile1 build-essential unzip ca-certificates \
    && rm -rf /var/lib/apt/lists/* \
    && python3 -m venv /opt/venv   # Ubuntu 24.04 installs `wheel` with apt and its requirements ask for a newer one: a venv avoids the clash (2026-12-20)
ENV PATH=/opt/venv/bin:$PATH

RUN pip install torch==2.7.1 torchaudio==2.7.1 --index-url https://download.pytorch.org/whl/cu128

RUN git clone https://github.com/RVC-Project/Retrieval-based-Voice-Conversion-WebUI.git /opt/RVC \
    && cd /opt/RVC && git checkout "${RVC_COMMIT}" \
    && chmod -R a+rwX /opt/RVC   # the container runs as the host user and links the weights and the outputs into it

# its requirements for CUDA 12.8, minus what a headless study does not use (the web UI, the GUI and the sound-device packages) and minus the CUDA
# build of onnxruntime (the study measures ONNX on its own, in the task of the same name). The first line of that file points to a mirror index: dropped.
RUN cd /opt/RVC && grep -v -E '^(--index-url|gradio|altair|anyio|fastapi|httpx|markdown-it-py|mdit-py-plugins|pydantic|pyparsing|starlette|uvicorn|websockets|FreeSimpleGUI|sounddevice|onnxruntime-gpu|torch|torchaudio)' requirments_cu128_py312.txt > /tmp/req.txt \
    && pip install -r /tmp/req.txt

COPY fetchlib.py /opt/fetchlib.py
COPY rvc/fetch.py rvc/entry.sh rvc/train_driver.py /opt/
RUN chmod +x /opt/entry.sh
ENV PYTHONPATH=/opt/RVC:/opt
ENTRYPOINT ["/opt/entry.sh"]
