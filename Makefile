.PHONY: run build test vet fmt tidy

run:
	go run ./cmd/server

build:
	go build -o bin/tuth-server ./cmd/server

test:
	go test ./... -cover

vet:
	go vet ./...

fmt:
	gofmt -s -w .

tidy:
	go mod tidy
