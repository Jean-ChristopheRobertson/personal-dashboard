FROM golang:1.27-alpine3.23 AS build
WORKDIR /src
COPY services/weather-service/ ./services/weather-service/
COPY services/shared/telemetry/ ./services/shared/telemetry/
WORKDIR /src/services/weather-service
RUN go mod download
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/weather-service ./cmd/weather-service

FROM scratch
COPY --from=build /out/weather-service /weather-service
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
EXPOSE 8080
USER 65532:65532
ENTRYPOINT ["/weather-service"]
