FROM swaggerapi/swagger-ui:v5.36.0 AS swagger-ui

FROM golang:1.27.1-alpine3.24 AS build

WORKDIR /src
COPY go.mod ./
COPY api/ ./api/
COPY cmd/gateway/ ./cmd/gateway/
RUN CGO_ENABLED=0 go build -trimpath -o /out/gateway ./cmd/gateway

FROM alpine:3.24

RUN apk add --no-cache ca-certificates
COPY --from=build /out/gateway /usr/local/bin/gateway
COPY --from=swagger-ui /usr/share/nginx/html/swagger-ui.css /usr/share/nginx/html/swagger-ui-bundle.js /usr/local/share/swagger-ui/

ENV SWAGGER_UI_DIR=/usr/local/share/swagger-ui
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/gateway"]
