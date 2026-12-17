.PHONY: run build test vet fmt tidy proto

run:
	go run ./cmd/server

build:
	go build -o bin/tuth-server ./cmd/server

proto:
	buf lint
	buf generate

test:
	go test ./... -cover

vet:
	go vet ./...

fmt:
	gofmt -s -w .

tidy:
	go mod tidy
