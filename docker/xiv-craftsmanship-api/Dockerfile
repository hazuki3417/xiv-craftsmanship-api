FROM golang:1.22-alpine@sha256:1699c10032ca2582ec89a24a1312d986a3f094aed3d5c1147b19880afe40e052 AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY main.go ./
COPY internal/ ./internal/

RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/main .

FROM alpine:3.23@sha256:469c9ea410b9215eaee7976ba6c0639039b444be8e5d638f7abbada189971eb2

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
