# The API: docker build --target api .
FROM golang:1.27.5-alpine@sha256:5f45016684b61f62471a0fb44e9f5db16a4583df2cd2897c8e601123415c124d AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd cmd
COPY internal internal
COPY eval eval
COPY test/site test/site
ARG VERSION=dev
ENV CGO_ENABLED=0
RUN --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o /hse ./cmd/hse && \
    go build -trimpath -ldflags "-s -w" -o /testsite ./test/site/cmd

# Uses data/index.bin if it is there, and downloads the released file if not. Both must match the pinned hash.
FROM build AS index
COPY scripts/index.sh scripts/index.sha256 /index/scripts/
COPY NOTICE data/index.bi[n] /index/data/
RUN /index/scripts/index.sh

# A small website with traps and a stand-in for the AI provider, for tests only.
FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab AS testsite
COPY --from=build /testsite /testsite
EXPOSE 8000
ENTRYPOINT ["/testsite"]

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab AS api
COPY --from=index /index/data /data
COPY --from=build /hse /hse
# Go cleans up sooner near this size, which leaves room to spare in a 512 MB machine.
ENV GOMEMLIMIT=300MiB
EXPOSE 8080
USER nonroot
HEALTHCHECK --interval=10s --timeout=3s --start-period=10s CMD ["/hse", "healthcheck"]
ENTRYPOINT ["/hse", "serve", "--index", "/data/index.bin"]
