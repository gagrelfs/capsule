[README.md](https://github.com/user-attachments/files/35575910/README.md)
# Capsule

A lightweight API service written in Go, ready to run locally or in Docker.

## Quick start

### Docker

```bash
git clone https://github.com/gagrelfs/capsule.git
cd capsule
docker compose up --build
```

### Local

Requires [Go](https://go.dev/dl/) (version in `go.mod`).

```bash
go mod download
go run ./cmd/api
```

## Project structure

```
cmd/api/             API entry point
internal/            Application code
Dockerfile
docker-compose.yml
```

## Development

```bash
go test ./...
```
