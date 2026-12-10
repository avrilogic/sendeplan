# sendeplan: the UI is built once, the binary for each target platform
# without emulation, the final image has ffmpeg for watching in the browser.

FROM --platform=$BUILDPLATFORM node:24-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json web/.npmrc ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS bin
ARG TARGETOS TARGETARCH TARGETVARIANT VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY gen ./gen
COPY web/*.go ./web/
COPY --from=web /src/web/build ./web/build
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH GOARM=${TARGETVARIANT#v} go build -tags webui -trimpath \
    -ldflags "-s -w -X main.version=${VERSION}" -o /out/sendeplan ./cmd/sendeplan

FROM alpine:3.22
RUN apk add --no-cache ffmpeg ca-certificates tzdata \
 && adduser -D -H -u 1000 sendeplan \
 && mkdir /data && chown sendeplan /data
COPY --from=bin /out/sendeplan /usr/local/bin/sendeplan
ENV SENDEPLAN_DATA=/data SENDEPLAN_LISTEN=:8080
VOLUME /data
EXPOSE 8080
USER sendeplan
HEALTHCHECK --interval=1m --timeout=5s CMD wget -qO- http://127.0.0.1:8080/healthz || exit 1
ENTRYPOINT ["sendeplan"]
