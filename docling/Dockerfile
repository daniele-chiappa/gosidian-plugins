# gosidian-docling: the docling plugin of gosidian, on the CPU, with
# LibreOffice for the office formats docling does not read.
FROM python:3.12-slim

ENV PIP_NO_CACHE_DIR=1 \
    PIP_DISABLE_PIP_VERSION_CHECK=1 \
    PYTHONUNBUFFERED=1 \
    HF_HOME=/models/hf \
    DOCLING_ARTIFACTS_PATH=/models/docling \
    OMP_NUM_THREADS=4

# LibreOffice turns doc, xls, ppt, rtf and the OpenDocument files into
# docx, xlsx and pptx, which docling reads (about 600 MB more). It comes
# from trixie-backports (26.8): the 25.2 of trixie grows without end on some
# .doc files, past 12 GB, which 26.8 converts in a second; the build fails
# on one older than 26. The Noto CJK fonts let it draw Chinese, Japanese
# and Korean (about 170 MB more): without them a page through PDF shows
# empty boxes, which the OCR and the pictures see. DejaVu draws Latin,
# Greek, Cyrillic, Arabic and Hebrew; the build fails if a script of these
# has no font. The upgrade takes Debian's security fixes the base image
# does not have yet (zlib).
RUN echo "deb http://deb.debian.org/debian trixie-backports main" > /etc/apt/sources.list.d/backports.list \
 && apt-get update \
 && apt-get upgrade -y --no-install-recommends \
 && apt-get install -y --no-install-recommends libglib2.0-0 libgl1 fonts-dejavu-core fonts-liberation2 fonts-noto-cjk \
 && apt-get install -y --no-install-recommends -t trixie-backports \
      libreoffice-writer-nogui libreoffice-calc-nogui libreoffice-impress-nogui \
 && rm -rf /var/lib/apt/lists/* \
 && v=$(dpkg-query -W -f '${Version}' libreoffice-core-nogui) \
 && { dpkg --compare-versions "$v" ge 4:26 || { echo "LibreOffice $v is older than 26"; exit 1; }; } \
 && for l in zh ja ko ar el ru he; do fc-list ":lang=$l" | grep -q . || { echo "no font for $l"; exit 1; }; done

# The CPU builds of torch: the CUDA ones are gigabytes the plugin never uses.
RUN pip install --index-url https://download.pytorch.org/whl/cpu torch==2.14.0 torchvision==0.29.0
# The rest resolves as PyPI stood on PYPI_BEFORE: the same build every time,
# and no package younger than two weeks at release (rapidocr 3.10.0 broke
# docling 2.130 two days after it came out).
ARG PYPI_BEFORE=2026-10-12T07:00:00Z
# Packages taken newer than PYPI_BEFORE, each as PyPI stood just after its
# release: Pillow 13, certifi, soupsieve, setuptools and opentelemetry-api
# for their advisories, and the docling packages that allow Pillow 13.
ARG PYPI_NEWER="pillow=2026-10-16T22:20:00Z certifi=2026-10-23T11:45:00Z soupsieve=2026-11-04T16:40:00Z setuptools=2026-10-19T20:15:00Z opentelemetry-api=2026-10-29T17:40:00Z doclang=2026-10-15T14:55:00Z docling-core=2026-10-22T14:05:00Z docling-parse=2026-10-21T12:02:00Z docling-ibm-models=2026-10-21T11:36:00Z"
COPY requirements.txt overrides.txt /app/
RUN pip install uv==0.12.19 \
 && uv pip install --system --exclude-newer "${PYPI_BEFORE}" \
      $(for p in ${PYPI_NEWER}; do printf -- '--exclude-newer-package %s ' "$p"; done) \
      --override /app/overrides.txt -r /app/requirements.txt \
 && pip uninstall -y uv

# The models live in the image: the plugin needs no network at run time.
RUN docling-tools models download -o /models/docling layout tableformer picture_classifier rapidocr \
 && chmod -R a+rX /models

# The licenses of what the image holds (THIRD_PARTY_NOTICES.md), and each
# model's beside it: a model folder renamed by docling fails the build, and
# the notices are checked again. Python's own copy of pip for new virtual
# environments goes: the plugin makes none, and its pip is an old one.
COPY licenses/ THIRD_PARTY_NOTICES.md /licenses/
RUN rm -f /usr/local/lib/python3.12/ensurepip/_bundled/pip-*.whl \
 && cd /models/docling \
 && cp /licenses/CDLA-Permissive-2.0.txt docling-project--docling-models/LICENSE \
 && cp /licenses/Apache-2.0.txt docling-project--docling-layout-heron/LICENSE \
 && cp /licenses/Apache-2.0.txt docling-project--docling-layout-heron-onnx/LICENSE \
 && cp /licenses/MIT.txt docling-project--DocumentFigureClassifier-v2.5/LICENSE \
 && cp /licenses/Apache-2.0.txt RapidOcr/LICENSE

COPY server.py /app/server.py
ARG VERSION=dev
ARG REVISION=
ENV PLUGIN_VERSION=${VERSION}
LABEL org.opencontainers.image.title="gosidian-docling" \
      org.opencontainers.image.description="The docling plugin of gosidian: documents to markdown with their pictures" \
      org.opencontainers.image.source="https://github.com/daniele-chiappa/gosidian-plugins" \
      org.opencontainers.image.url="https://github.com/daniele-chiappa/gosidian-plugins/tree/main/docling" \
      org.opencontainers.image.licenses="MIT" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${REVISION}"

USER 65532:65532
EXPOSE 8000
HEALTHCHECK --interval=30s --timeout=5s --start-period=120s --retries=3 \
  CMD ["python", "-c", "import urllib.request; urllib.request.urlopen('http://127.0.0.1:8000/health', timeout=4)"]
CMD ["python", "/app/server.py"]
