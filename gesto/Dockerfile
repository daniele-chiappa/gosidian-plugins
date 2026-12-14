# gosidian-gesto: Gesto's exercises for gosidian's agents (catalog,
# validate, render) and its viewer page. It builds on the image of gesto's
# own repository (GESTO_IMAGE), which holds the `gesto` command, Mesa's
# software Vulkan (lavapipe) and the web package. A release pins it by
# digest (the workflow checks); a local build passes its own.
ARG GESTO_IMAGE=ghcr.io/daniele-chiappa/gesto:0.1.0@sha256:7daecb8ae3383420087e834d9aafbb59a70fe990cedcda5e1003f9999d83b287
# Go's patch release by name, on Alpine 3.24 as before
# (golang:1.27-alpine moves the day one is out, and with 1.27.5 to
# Alpine 3.25); Dependabot moves it after its two weeks.
FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine3.24 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
COPY scripts/licenses.sh ./scripts/
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
      -ldflags "-s -w -X main.version=${VERSION}" -o /out/gosidian-gesto . \
 && GOOS=$TARGETOS GOARCH=$TARGETARCH sh scripts/licenses.sh /out/licenses

FROM ${GESTO_IMAGE}
USER root
# The base's packages at their latest fixes: an image lags the repository.
RUN apk upgrade --no-cache
ARG VERSION=dev
ARG REVISION=
LABEL org.opencontainers.image.title="gosidian-gesto" \
      org.opencontainers.image.description="Gesto's exercises for gosidian: catalogue, validation and rendering without a GPU, and the viewer" \
      org.opencontainers.image.source="https://github.com/daniele-chiappa/gosidian-plugins" \
      org.opencontainers.image.licenses="MIT" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${REVISION}"
COPY --from=build /out/gosidian-gesto /usr/local/bin/gosidian-gesto
COPY --from=build /out/licenses /licenses/go-modules
COPY THIRD_PARTY_NOTICES.md /licenses/
# Renders write under /tmp, and lavapipe keeps its shader cache there: the
# container can run read-only with a tmpfs on /tmp.
ENV HOME=/tmp XDG_CACHE_HOME=/tmp/cache WGPU_BACKEND=vulkan
USER 65532:65532
EXPOSE 8000
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD ["/usr/local/bin/gosidian-gesto", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/gosidian-gesto"]
