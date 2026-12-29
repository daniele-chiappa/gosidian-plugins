#!/bin/sh
# test.sh [unittest flags]: the tests of the plugin around docling-rs
# (test_convert.py), of what it does beside it (test_gaps.py), of what it
# shares with the docling plugin (test_documents.py) and of the page it
# serves (test_browser.py), in Python 3.12 with the server's packages, at the image's versions and as PyPI stood
# on its PYPI_BEFORE: not the image, whose binary and models a stand-in made
# by the tests replaces.
set -eu
cd "$(dirname "$0")/.."
# The files the two plugins share are the same in both.
for f in documents.py test_documents.py; do
  cmp "$f" "../docling/$f" || { echo "$f: copy the changed one over the other" >&2; exit 1; }
done
PYPI_BEFORE=$(sed -n 's/^ARG PYPI_BEFORE=//p' Dockerfile)
NEWER=$(sed -n 's/^ARG PYPI_NEWER="\(.*\)"$/\1/p' Dockerfile | sed 's/[^ ][^ ]*/--exclude-newer-package &/g')
docker run --rm -v "$PWD:/src:ro" -w /src -e PYTHONDONTWRITEBYTECODE=1 -e PIP_DISABLE_PIP_VERSION_CHECK=1 python:3.12-slim sh -c "
  pip install -q --root-user-action=ignore uv==0.12.19 &&
  uv pip install -q --system --exclude-newer '$PYPI_BEFORE' $NEWER -r requirements.txt &&
  python -m unittest ${*:--v} test_convert test_gaps test_documents test_browser"
# What the page makes of a document, in Node.
docker run --rm -v "$PWD:/src:ro" -w /src node:24-alpine node --test browser/convert.test.js browser/notes.test.js browser/gaps.test.js
