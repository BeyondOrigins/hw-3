FROM golang:1.27.1-alpine3.24 AS build

WORKDIR /src
COPY go.mod ./
COPY cmd/analyze/ ./cmd/analyze/
RUN CGO_ENABLED=0 go build -trimpath -o /out/analyze ./cmd/analyze

FROM alpine:3.24

RUN apk add --no-cache ca-certificates \
    && mkdir -p /data/reports \
    && chown 65532:65532 /data/reports
COPY --from=build /out/analyze /usr/local/bin/analyze

ENV REPORTS_DIR=/data/reports
USER 65532:65532
EXPOSE 8081
ENTRYPOINT ["/usr/local/bin/analyze"]
