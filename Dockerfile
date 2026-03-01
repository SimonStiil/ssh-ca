# Build stage
FROM golang:1.22-alpine AS builder

WORKDIR /build

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -trimpath -ldflags="-s -w" \
    -o ssh-ca ./cmd/server

# Final stage - distroless
FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=builder /build/ssh-ca /ssh-ca

EXPOSE 8080

ENTRYPOINT ["/ssh-ca"]
