# syntax=docker/dockerfile:1

# Tests run with `make test` and `make e2e`, not in the image build.
FROM golang:1.27.5-alpine AS go
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY web ./web
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=go /out/server /server
USER nonroot:nonroot
EXPOSE 8080
ENV PORT=8080
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s CMD ["/server", "-healthcheck"]
ENTRYPOINT ["/server"]
