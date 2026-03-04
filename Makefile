.PHONY: build run test clean

build:
	go build -o bin/claude-router ./cmd/router
	go build -o bin/cr ./cmd/cr

run: build
	./bin/claude-router

test:
	go test ./... -v -count=1

clean:
	rm -rf bin/ logs/
