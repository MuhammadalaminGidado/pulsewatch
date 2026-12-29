# Build stage: compile the Go API and prober binary.
FROM golang:1.27-alpine AS build
WORKDIR /src
ENV CGO_ENABLED=0
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -trimpath -ldflags="-s -w" -o /out/pulsewatch ./cmd/pulsewatch \
 && go build -trimpath -ldflags="-s -w" -o /out/pulsewatch-seed ./cmd/pulsewatch-seed

# Runtime stage: minimal image with CA certificates for outbound HTTPS probes.
FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata
COPY --from=build /out/pulsewatch /usr/local/bin/pulsewatch
COPY --from=build /out/pulsewatch-seed /usr/local/bin/pulsewatch-seed
EXPOSE 8080
USER nobody
ENTRYPOINT ["/usr/local/bin/pulsewatch"]
