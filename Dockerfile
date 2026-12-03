ARG GO_IMAGE=golang:1.26
ARG BASE_IMAGE=alpine:3.22

FROM ${GO_IMAGE} AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/node-benchmark-controller ./cmd/node-benchmark-controller

FROM scratch AS controller
COPY --from=build /out/node-benchmark-controller /node-benchmark-controller
USER 65534:65534
ENTRYPOINT ["/node-benchmark-controller"]

FROM ${BASE_IMAGE} AS benchmark
RUN apk add --no-cache sysbench
COPY --chmod=755 benchmark/run.sh /usr/local/bin/benchmark
USER 65534:65534
ENTRYPOINT ["/usr/local/bin/benchmark"]