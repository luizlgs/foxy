.PHONY: run build vet tidy test

run:
	go run ./cmd/foxy

build:
	go build -o bin/foxy ./cmd/foxy

vet:
	go vet ./...

tidy:
	go mod tidy

test:
	go test ./...   
