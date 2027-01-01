# The image for an app catalog (ProxMenux): the program, its dashboard and the system libraries. No engines, models or browser: /setup/ downloads what
# the person chooses into the volume of the install (spec proxmenux-image). Built from the Linux archive of a release, not from the sources
# (scripts/build-proxmenux-image.sh stages the context).
FROM ubuntu:24.04
ARG VERSION=dev
ARG SOURCE=https://github.com/privadosIA/veritmo
LABEL org.opencontainers.image.title="veritmo" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.source="${SOURCE}" \
      org.opencontainers.image.licenses="Apache-2.0"
ENV DEBIAN_FRONTEND=noninteractive
# the engines bring their own CUDA libraries; the driver's come from the NVIDIA runtime of the host, Vulkan's (Intel, AMD) from these packages; the
# rest is what ffmpeg, the engines and the Chrome that /setup/ downloads need
RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        ca-certificates curl unzip xz-utils tini ffmpeg git libgomp1 libvulkan1 mesa-vulkan-drivers \
        fonts-liberation fonts-noto-color-emoji fontconfig \
        libasound2t64 libatk-bridge2.0-0t64 libatk1.0-0t64 libcairo2 libcups2t64 libdbus-1-3 libdrm2 libgbm1 libglib2.0-0t64 \
        libnspr4 libnss3 libpango-1.0-0 libsm6 libx11-6 libxcb1 libxcomposite1 libxdamage1 libxext6 libxfixes3 libxkbcommon0 libxrandr2 \
    && rm -rf /var/lib/apt/lists/*
COPY veritmo /opt/veritmo
COPY entrypoint.sh /usr/local/bin/entrypoint.sh
RUN chmod 755 /usr/local/bin/entrypoint.sh \
    && ln -s /opt/veritmo/veritmo /usr/local/bin/veritmo \
    && mkdir -p /data /models /media && chown 10001:10001 /data /models /media
# three volumes: the install (programs, configuration, database), the models and the results
VOLUME ["/data", "/models", "/media"]
ENV HOME=/data/home \
    XDG_CONFIG_HOME=/data/config \
    XDG_CACHE_HOME=/data/cache \
    MODELS_DIR=/models \
    MEDIA_DIR=/media \
    NVIDIA_VISIBLE_DEVICES=all \
    NVIDIA_DRIVER_CAPABILITIES=compute,utility,graphics,video
WORKDIR /data
USER 10001:10001
EXPOSE 4666
HEALTHCHECK --interval=30s --timeout=5s --start-period=60s CMD curl -fsS http://127.0.0.1:4666/api/health >/dev/null || exit 1
ENTRYPOINT ["/usr/bin/tini", "--", "/usr/local/bin/entrypoint.sh"]
CMD ["serve"]
