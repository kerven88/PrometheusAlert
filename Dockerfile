ARG GO_IMAGE=golang:1.26-alpine3.23
ARG ALPINE_IMAGE=alpine:3.23

FROM ${GO_IMAGE} AS builder

WORKDIR $GOPATH/src/github.com/feiyu563/PrometheusAlert

RUN apk update && \
    apk add --no-cache gcc g++ sqlite-libs make git

ENV GO111MODULE on

ENV GOPROXY https://goproxy.cn,direct

COPY . $GOPATH/src/github.com/feiyu563/PrometheusAlert

RUN go build

# -----------------------------------------------------------------------------
FROM ${ALPINE_IMAGE}

LABEL maintainer="jikun.zhang"

RUN apk update && \
    apk add --no-cache tzdata && \
    cp /usr/share/zoneinfo/Asia/Shanghai /etc/localtime && \
    echo "Asia/Shanghai" > /etc/timezone && \
	mkdir -p /app/logs && \
    apk add --no-cache sqlite-libs curl sqlite

WORKDIR /app

COPY --from=builder /go/src/github.com/feiyu563/PrometheusAlert/PrometheusAlert .

COPY db/PrometheusAlertDB.db /opt/PrometheusAlertDB.db

COPY conf/app-example.conf conf/app.conf

COPY db db

COPY static static

COPY views views

COPY docker-entrypoint.sh docker-entrypoint.sh

ENTRYPOINT [ "/bin/sh", "/app/docker-entrypoint.sh" ]
