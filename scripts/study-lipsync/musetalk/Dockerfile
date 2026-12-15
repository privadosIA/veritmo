# MuseTalk 1.5 (Tencent): re-syncs the mouth region (face crop) of an existing video to new audio. Study only (docs/LIPSYNC_STUDY.md).
# Build context: scripts/study-lipsync/. The weights are NOT in the image: they are fetched at launch (fetch.py) into /weights.
#
# CUDA 12.8 + PyTorch 2.7.1 (cu128) for the RTX 5060 cards (sm_120). The repository asks for torch 2.0.1+cu118 and mmcv 2.0.1, which has no
# prebuilt ops for that: mmcv is compiled here for sm_89 (the 4070) and sm_120 (about 20-40 minutes). THIS IS THE FRAGILE PART OF THE STUDY:
# mmcv 2.0.1 predates torch 2.7, so the compile can fail; if it does, that is the result to report (see README.md), not a reason to go on.
FROM nvidia/cuda:12.8.1-cudnn-devel-ubuntu22.04

# https://github.com/TMElyralab/MuseTalk (MIT) at the commit this study was written against (2026-12-09).
ARG MUSETALK_COMMIT=c7513c27150a86d8c11222a5058940269fd06196
ARG MAX_JOBS=4

ENV DEBIAN_FRONTEND=noninteractive PYTHONUNBUFFERED=1 PIP_NO_CACHE_DIR=1
RUN apt-get update && apt-get install -y --no-install-recommends \
        python3 python3-pip python3-dev git ffmpeg libsndfile1 libgl1 libglib2.0-0 ninja-build build-essential ca-certificates \
    && rm -rf /var/lib/apt/lists/* \
    && ln -sf /usr/bin/python3 /usr/local/bin/python

RUN pip install torch==2.7.1 torchvision==0.22.1 torchaudio==2.7.1 --index-url https://download.pytorch.org/whl/cu128 \
    && pip install "numpy==1.26.4" setuptools wheel packaging ninja

RUN git clone https://github.com/TMElyralab/MuseTalk.git /opt/MuseTalk \
    && cd /opt/MuseTalk && git checkout "${MUSETALK_COMMIT}"

# The OpenMMLab stack of its README (mmengine, mmcv 2.0.1, mmdet 3.1.0, mmpose 1.1.0) for the pose model of the face crop. mmcv is built with its
# CUDA ops; mmdet and mmpose go in without their dependencies (mmpose asks for chumpy, which no longer builds) and with the ones they really use.
# mmcv 2.0.1 compiles with -std=c++14 and torch 2.7 needs C++17 (first build, 2026-12-09: "You need C++17 to compile PyTorch"): the one change is
# that flag in its setup.py, built from the sdist.
RUN pip install mmengine addict yapf pyyaml regex \
    && mkdir /tmp/mmcv-src && cd /tmp/mmcv-src \
    && pip download --no-deps --no-binary :all: --no-build-isolation "mmcv==2.0.1" \
    && tar xzf mmcv-2.0.1.tar.gz && cd mmcv-2.0.1 && grep -rl 'c++14' . | xargs sed -i 's/c++14/c++17/g' \
    && MMCV_WITH_OPS=1 FORCE_CUDA=1 TORCH_CUDA_ARCH_LIST="8.9;12.0" MAX_JOBS="${MAX_JOBS}" pip install . --no-build-isolation \
    && cd / && rm -rf /tmp/mmcv-src \
    && pip install --no-deps "mmdet==3.1.0" "mmpose==1.1.0" \
    && pip install pycocotools scipy shapely six terminaltables matplotlib json_tricks munkres xtcocotools

# the rest of its requirements, without the numpy/tensorflow/tensorboard/gradio lines (training and the web UI are not used; tensorflow 2.12 asks
# for numpy < 1.24, which torch 2.7 does not need)
RUN cd /opt/MuseTalk \
    && grep -v -i -E '^(numpy|tensorflow|tensorboard|gradio)' requirements.txt > /tmp/req.txt \
    && pip install -r /tmp/req.txt \
    && pip install "numpy==1.26.4" \
    && chmod -R a+rwX /opt/MuseTalk
# (a package of requirements.txt pulls numpy 2.x, which the OpenCV of the repository was not built for: "numpy.core.multiarray failed to import")

COPY lib/fetchlib.py /opt/fetchlib.py
COPY musetalk/fetch.py /opt/fetch.py
COPY musetalk/entry.sh /opt/entry.sh
RUN chmod +x /opt/entry.sh && pip install "huggingface_hub>=0.25,<1" gdown requests
# torch >= 2.6 loads with weights_only=True: the pinned DWPose/mmpose checkpoints are old pickles (same switch as the syncnet image)
ENV WEIGHTS=/weights HF_HOME=/tmp/hf TORCH_HOME=/weights/torch TORCH_FORCE_NO_WEIGHTS_ONLY_LOAD=1
WORKDIR /opt/MuseTalk
# Not root; run.sh starts the container with the user's own --user, which takes precedence (the weights folder is theirs).
RUN useradd --create-home --uid 10001 app
USER app
ENTRYPOINT ["/opt/entry.sh"]
