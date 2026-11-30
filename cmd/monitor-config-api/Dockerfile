ARG GO_IMAGE=golang:1.26-alpine3.23
FROM ${GO_IMAGE} AS build
WORKDIR /src
COPY go.mod go.sum ./
COPY internal/monitorconfig ./internal/monitorconfig
COPY cmd/monitor-config-api ./cmd/monitor-config-api
RUN CGO_ENABLED=0 go build -trimpath -o /out/monitor-config-api ./cmd/monitor-config-api

FROM alpine:3.23
COPY --from=build /out/monitor-config-api /usr/local/bin/monitor-config-api
USER 65534:65534
ENTRYPOINT ["/usr/local/bin/monitor-config-api"]
