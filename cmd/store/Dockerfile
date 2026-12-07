FROM golang:1.27.1-alpine3.24 AS build

WORKDIR /src
COPY go.mod ./
COPY cmd/store/ ./cmd/store/
RUN CGO_ENABLED=0 go build -trimpath -o /out/store ./cmd/store

FROM alpine:3.24

RUN apk add --no-cache ca-certificates \
    && mkdir /data \
    && chown 65532:65532 /data
COPY --from=build /out/store /usr/local/bin/store

ENV STORE_DIR=/data
USER 65532:65532
EXPOSE 8082
ENTRYPOINT ["/usr/local/bin/store"]
