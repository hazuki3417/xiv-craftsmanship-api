FROM golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY main.go ./
COPY internal/ ./internal/

RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/main .

FROM alpine:3.25@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e

ENV STAGE=
ENV PORT=
ENV POSTGRE_SQL_HOST=
ENV POSTGRE_SQL_USERNAME=
ENV POSTGRE_SQL_PASSWORD=
ENV POSTGRE_SQL_DB=

WORKDIR /app
COPY --from=builder /out/main ./main

USER 65532:65532

EXPOSE 8080

ENTRYPOINT ["./main"]

HEALTHCHECK --interval=30s --timeout=10s --retries=3 \
  CMD wget --quiet --spider http://127.0.0.1:8080/health || exit 1
