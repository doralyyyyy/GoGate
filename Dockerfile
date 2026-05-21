FROM golang:1.26-alpine AS build

WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal

RUN go build -o /out/gateway ./cmd/gateway && \
    go build -o /out/backend ./cmd/backend

FROM alpine:3.20

WORKDIR /app
COPY --from=build /out/gateway /app/gateway
COPY --from=build /out/backend /app/backend
COPY configs /app/configs

EXPOSE 8080

ENTRYPOINT ["/app/gateway"]
CMD ["-config", "configs/gateway.yaml"]
