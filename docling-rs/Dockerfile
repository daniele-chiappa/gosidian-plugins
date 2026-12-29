# gosidian-docling-rs: the docling.rs plugin of gosidian, on the CPU. The
# reader is the docling-rs binary of the project's own image, with its
# models; the plugin around it is Python, with docling-core for the
# markdown. No torch, no LibreOffice.

# docling.rs, by version and digest. Its speech and chunking models go: the
# plugin converts documents.
FROM ghcr.io/docling-project/docling-rs:2.117.3@sha256:2622bd6f70a520c9d3a4f646bef2871ade72cff83410a5c64d570478fee24b20 AS engine
USER root
RUN rm -rf /app/.models/asr /app/.models/chunk \
 && /usr/local/bin/docling-rs --version

# The page that converts in the browser (browser.py): its files, and
# docling.rs compiled to WebAssembly from npm, by version and hash, the same
# version as the binary above so that both read a document the same way.
# Each file compressed once, here.
FROM node:24.22.3-alpine@sha256:116b800c3754b440ee0aa3ed2f20f5bf3d99a554bfd9adeea09ea8017f6e85f5 AS page
ARG WASM_VERSION=2.117.3
ARG WASM_SHA512=fd77806ac944225d0faee55c711aff1fd79a91f6f140a3499e85aeadff33e3d4b0502ba9b80d8c4eaf3a163856c19f71b3d61d1014c331117a9b6872700896a1
COPY browser/ /page/
COPY scripts/pack.mjs /tmp/pack.mjs
RUN wget -q -O /tmp/wasm.tgz "https://registry.npmjs.org/docling.rs-wasm/-/docling.rs-wasm-${WASM_VERSION}.tgz" \
 && echo "${WASM_SHA512}  /tmp/wasm.tgz" | sha512sum -c - \
 && mkdir -p /tmp/wasm "/page/engine-${WASM_VERSION}" /page/licenses \
 && tar -xzf /tmp/wasm.tgz -C /tmp/wasm \
 && cp /tmp/wasm/package/web/docling_wasm.js /tmp/wasm/package/web/docling_wasm_bg.wasm "/page/engine-${WASM_VERSION}/" \
 && cp /tmp/wasm/package/LICENSE /page/licenses/docling.rs-MIT.txt \
 && cp /tmp/wasm/package/LICENSE-adobe-glyph-list.txt /page/licenses/adobe-glyph-list.txt \
 && rm -f /page/*.test.js \
 && node /tmp/pack.mjs /page \
 && chmod -R a+rX /page

FROM python:3.12-slim

ENV PIP_NO_CACHE_DIR=1 \
    PIP_DISABLE_PIP_VERSION_CHECK=1 \
    PYTHONUNBUFFERED=1 \
    DOCLING_RS_MODELS_DIR=/models \
    DOCLING_RS_SYSTEM_FONTS=0 \
    DOCLING_RS_FONT_DIRS=/usr/share/fonts/truetype/liberation:/usr/share/fonts/truetype/dejavu

# Debian's security fixes the base image does not have yet, and the fonts
# docling.rs draws a PDF's unembedded text with, as its own image has them.
RUN apt-get update \
 && apt-get upgrade -y --no-install-recommends \
 && apt-get install -y --no-install-recommends fonts-dejavu-core fonts-dejavu-mono fonts-liberation libgomp1 \
 && rm -rf /var/lib/apt/lists/*

# The packages resolve as PyPI stood on PYPI_BEFORE: the same build every
# time, and no package younger than two weeks at release.
ARG PYPI_BEFORE=2026-10-12T07:00:00Z
# Packages taken newer than PYPI_BEFORE, each as PyPI stood just after its
# release: Pillow 13, certifi and opentelemetry-api for their advisories,
# pip, and docling-core 2.107.1 with the doclang 0.9 it needs. Python's own
# copy of pip for new virtual environments goes: the plugin makes none, and
# its pip is an old one.
ARG PYPI_NEWER="pillow=2026-10-16T22:20:00Z certifi=2026-10-23T11:45:00Z opentelemetry-api=2026-10-29T17:40:00Z pip=2026-11-02T20:40:00Z doclang=2026-10-30T13:25:00Z docling-core=2026-11-16T10:00:00Z"
COPY requirements.txt /app/requirements.txt
RUN pip install uv==0.12.19 \
 && uv pip install --system --exclude-newer "${PYPI_BEFORE}" \
      $(for p in ${PYPI_NEWER}; do printf -- '--exclude-newer-package %s ' "$p"; done) -r /app/requirements.txt \
 && pip uninstall -y uv \
 && rm -f /usr/local/lib/python3.12/ensurepip/_bundled/pip-*.whl

# The binary and the models, with the notices and the licence texts
# docling.rs ships beside them (MODELS_NOTICE.md, models.json, LICENSE-*).
COPY --from=engine /usr/local/bin/docling-rs /usr/local/bin/docling-rs
COPY --from=engine /app/.models /models

# The licenses of what the image holds (THIRD_PARTY_NOTICES.md).
COPY licenses/ THIRD_PARTY_NOTICES.md /licenses/

COPY server.py documents.py gaps.py browser.py /app/
COPY --from=page /page /app/browser
ARG VERSION=dev
ARG REVISION=
ENV PLUGIN_VERSION=${VERSION}
LABEL org.opencontainers.image.title="gosidian-docling-rs" \
      org.opencontainers.image.description="The docling.rs plugin of gosidian: documents to markdown with their pictures, with the Rust port of docling" \
      org.opencontainers.image.source="https://github.com/daniele-chiappa/gosidian-plugins" \
      org.opencontainers.image.url="https://github.com/daniele-chiappa/gosidian-plugins/tree/main/docling-rs" \
      org.opencontainers.image.licenses="MIT" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${REVISION}"

USER 65532:65532
WORKDIR /tmp
EXPOSE 8000
HEALTHCHECK --interval=30s --timeout=5s --start-period=30s --retries=3 \
  CMD ["python", "-c", "import urllib.request; urllib.request.urlopen('http://127.0.0.1:8000/health', timeout=4)"]
CMD ["python", "/app/server.py"]
