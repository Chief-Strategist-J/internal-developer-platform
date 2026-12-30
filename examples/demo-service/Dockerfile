FROM golang:1.23-alpine AS builder
WORKDIR /app
COPY go.mod ./
COPY main.go ./
RUN CGO_ENABLED=0 GOOS=linux go build -o /demo-service ./main.go

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=builder /demo-service /demo-service
EXPOSE 8080
USER 65532:65532
ENTRYPOINT ["/demo-service"]
