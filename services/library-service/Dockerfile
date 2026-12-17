FROM golang:1.27-alpine3.23 AS build
WORKDIR /src
COPY services/library-service/ ./services/library-service/
COPY services/shared/telemetry/ ./services/shared/telemetry/
WORKDIR /src/services/library-service
RUN go mod download
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/library-service ./cmd/library-service

FROM scratch
COPY --from=build /out/library-service /library-service
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
EXPOSE 8083
USER 65532:65532
ENTRYPOINT ["/library-service"]
