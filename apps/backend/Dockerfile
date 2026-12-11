# APEXIS API (Go) — multi-stage: build static binary แล้ววางบน alpine (มี CA ไว้เรียกบริการกรมสรรพากร, tzdata, wget สำหรับ healthcheck)
# build: docker build -t apexis-api apps/backend
# คำสั่งย่อย: (ไม่ใส่) = รัน migration ที่รอแล้วเปิด server, `migrate`, `migrate status`, `reset-password <email>`

FROM golang:1.26-alpine AS build
WORKDIR /src
ENV CGO_ENABLED=0 GOTOOLCHAIN=auto
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN go build -trimpath -ldflags="-s -w" -o /out/apexis-api ./cmd/api

FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S apexis && adduser -S -G apexis -H apexis
ENV TZ=Asia/Bangkok HTTP_ADDR=:8080
COPY --from=build /out/apexis-api /usr/local/bin/apexis-api
USER apexis
EXPOSE 8080
HEALTHCHECK --interval=15s --timeout=3s --start-period=60s --retries=3 \
    CMD wget -q -O /dev/null http://127.0.0.1:8080/healthz || exit 1
ENTRYPOINT ["apexis-api"]
