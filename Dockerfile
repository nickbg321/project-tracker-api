# syntax=docker/dockerfile:1
# Production image. Development uses Dockerfile.dev.

FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /api ./cmd/api

FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /api /api
EXPOSE 8080
ENTRYPOINT ["/api"]
CMD ["serve"]
