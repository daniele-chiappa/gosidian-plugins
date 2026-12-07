# gosidian-ocr: the OCR plugin of gosidian. The model, MinerU2.5, runs in a
# server of its own (a llama-server or vLLM, on a GPU): the image holds its
# client, PDFium to draw the pages, and the plugin.
FROM python:3.12-slim

ENV PIP_NO_CACHE_DIR=1 \
    PIP_DISABLE_PIP_VERSION_CHECK=1 \
    PYTHONUNBUFFERED=1

# Debian's security fixes the base image does not have yet (zlib).
RUN apt-get update \
 && apt-get upgrade -y --no-install-recommends \
 && rm -rf /var/lib/apt/lists/*

# The packages resolve as PyPI stood on PYPI_BEFORE: the same build every
# time, and no package younger than two weeks at release.
ARG PYPI_BEFORE=2026-10-12T07:00:00Z
# Packages taken newer than PYPI_BEFORE, each as PyPI stood just after its
# release: Pillow 13, certifi and opentelemetry-api for their advisories,
# pip, and pypdfium2 5.15.2 with its newer PDFium. Python's own copy of pip
# for new virtual environments goes: the plugin makes none, and its pip is
# an old one.
ARG PYPI_NEWER="pillow=2026-10-16T22:20:00Z certifi=2026-10-23T11:45:00Z opentelemetry-api=2026-10-29T17:40:00Z pip=2026-11-02T20:40:00Z pypdfium2=2026-11-09T15:40:00Z"
COPY requirements.txt /app/requirements.txt
RUN pip install uv==0.12.19 \
 && uv pip install --system --exclude-newer "${PYPI_BEFORE}" \
      $(for p in ${PYPI_NEWER}; do printf -- '--exclude-newer-package %s ' "$p"; done) -r /app/requirements.txt \
 && pip uninstall -y uv \
 && rm -f /usr/local/lib/python3.12/ensurepip/_bundled/pip-*.whl

# The licenses of what the image holds (THIRD_PARTY_NOTICES.md).
COPY licenses/ THIRD_PARTY_NOTICES.md /licenses/

COPY server.py /app/server.py
ARG VERSION=dev
ARG REVISION=
ENV PLUGIN_VERSION=${VERSION}
LABEL org.opencontainers.image.title="gosidian-ocr" \
      org.opencontainers.image.description="The OCR plugin of gosidian: scans and hard PDFs to markdown with an OCR vision model" \
      org.opencontainers.image.source="https://github.com/daniele-chiappa/gosidian-plugins" \
      org.opencontainers.image.url="https://github.com/daniele-chiappa/gosidian-plugins/tree/main/ocr" \
      org.opencontainers.image.licenses="MIT" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${REVISION}"

USER 65532:65532
EXPOSE 8000
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 \
  CMD ["python", "-c", "import urllib.request; urllib.request.urlopen('http://127.0.0.1:8000/health', timeout=4)"]
CMD ["python", "/app/server.py"]
