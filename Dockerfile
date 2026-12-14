# syntax=docker/dockerfile:1
# ckiiya-phone: API, web UI and Asterisk config generator, as one small static binary.

FROM node:22-alpine AS web
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN --mount=type=secret,id=ca,target=/run/secrets/ca,required=false \
    NODE_EXTRA_CA_CERTS=/run/secrets/ca npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

FROM golang:1.26-alpine AS go
WORKDIR /src
COPY control/go.mod control/go.sum ./
# An optional "ca" build secret lets builds work behind a TLS-intercepting proxy.
RUN --mount=type=secret,id=ca,target=/etc/ssl/certs/ca-certificates.crt,required=false go mod download
COPY control/ ./
COPY --from=web /web/dist/ ./internal/webui/dist/
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -tags timetzdata -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/ckiiya-phone ./cmd/ckiiya-phone

FROM alpine:3.22
COPY --from=go /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
RUN addgroup -g 10001 phone && adduser -D -H -u 10001 -G phone phone \
 && mkdir -p /var/lib/ckiiya-phone && chown phone:phone /var/lib/ckiiya-phone
COPY --from=go /out/ckiiya-phone /usr/local/bin/ckiiya-phone
USER phone
VOLUME /var/lib/ckiiya-phone
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/ckiiya-phone"]
