# Vevo2 (Amphion): style-preserved singing voice conversion. Study only (docs/VOICE_CONVERSION_STUDY.md).
# Build context: scripts/study-voice-conversion/ (lib.sh does it). The weights are NOT in the image (CC BY-NC-ND 4.0): fetch.py puts them in /weights.
#
# CUDA 12.8 + PyTorch 2.7.1 (cu128): the wheels that carry kernels for the RTX 5060 cards (sm_120). Amphion's README asks for Python 3.10 (Ubuntu 22.04's).
FROM nvidia/cuda:12.8.1-cudnn-runtime-ubuntu22.04

# https://github.com/open-mmlab/Amphion (MIT) at the latest commit of main on 2026-12-20 ("Vevo2 Release (#481)").
ARG AMPHION_COMMIT=26f6883110181f1dbfe95c70a7c7dbaf4de5f42a

ENV DEBIAN_FRONTEND=noninteractive PYTHONUNBUFFERED=1 PIP_NO_CACHE_DIR=1
RUN apt-get update && apt-get install -y --no-install-recommends \
        python3 python3-pip python3-dev git ffmpeg libsndfile1 build-essential ca-certificates \
    && rm -rf /var/lib/apt/lists/* \
    && ln -sf /usr/bin/python3 /usr/local/bin/python

RUN pip install torch==2.7.1 torchvision==0.22.1 torchaudio==2.7.1 --index-url https://download.pytorch.org/whl/cu128

RUN git clone https://github.com/open-mmlab/Amphion.git /opt/Amphion \
    && cd /opt/Amphion && git checkout "${AMPHION_COMMIT}" \
    && chmod -R a+rwX /opt/Amphion   # the container runs as the host user and links the weights into it

# its own requirements (praat-parselmouth, torchcrepe, openai-whisper) plus what vevo2_utils.py and the modules it imports ask for and the README does not
# list (found by reading the imports, then by importing the script in a scratch container until it loaded, 2026-12-20: `pyworld`, `ruamel.yaml` and `six` were missing; they are a result to write down, not a reason to patch the code).
RUN pip install -r /opt/Amphion/models/svc/vevo2/requirements.txt \
    && pip install "numpy<2" librosa soundfile scipy einops json5 safetensors accelerate "transformers>=4.46,<4.50" huggingface_hub pyyaml tqdm ipython pyworld ruamel.yaml six

COPY fetchlib.py /opt/fetchlib.py
COPY vevo2/fetch.py vevo2/entry.sh /opt/
RUN chmod +x /opt/entry.sh
ENV XDG_CACHE_HOME=/weights/cache PYTHONPATH=/opt/Amphion:/opt
ENTRYPOINT ["/opt/entry.sh"]
