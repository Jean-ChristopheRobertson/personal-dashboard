FROM golang:1.27-alpine3.23 AS build
WORKDIR /src
COPY services/nhl-service/ ./services/nhl-service/
COPY services/shared/telemetry/ ./services/shared/telemetry/
WORKDIR /src/services/nhl-service
RUN go mod download
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/nhl-service ./cmd/nhl-service

FROM scratch
COPY --from=build /out/nhl-service /nhl-service
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
EXPOSE 8081
USER 65532:65532
ENTRYPOINT ["/nhl-service"]
