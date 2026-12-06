FROM golang:1.27.1-alpine3.24 AS build

WORKDIR /src
COPY go.mod ./
COPY cmd/gateway/ ./cmd/gateway/
RUN CGO_ENABLED=0 go build -trimpath -o /out/gateway ./cmd/gateway

FROM alpine:3.24

RUN apk add --no-cache ca-certificates
COPY --from=build /out/gateway /usr/local/bin/gateway

USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/gateway"]
