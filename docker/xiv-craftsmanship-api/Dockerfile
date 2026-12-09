FROM golang:1.25-alpine@sha256:1ae0735f00daffa3aaf1363a5184c0d2dc55c78e3db4ec70241cdac97bf84b59 AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY main.go ./
COPY internal/ ./internal/

RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/main .

FROM alpine:3.25@sha256:69447917796609cfd4bc55d0e4989e311549510ca3c5ee4eb768e25dce5f78bc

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
