FROM golang:1.27-alpine3.23 AS build
WORKDIR /src
COPY services/task-service/ ./services/task-service/
COPY services/shared/telemetry/ ./services/shared/telemetry/
WORKDIR /src/services/task-service
RUN go mod download
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/task-service ./cmd/task-service
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate

FROM scratch
COPY --from=build /out/task-service /task-service
COPY --from=build /out/migrate /migrate
COPY db/migrations/ /migrations/
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
EXPOSE 8082
USER 65532:65532
ENTRYPOINT ["/task-service"]
