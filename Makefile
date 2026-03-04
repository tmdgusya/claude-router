.PHONY: build run test clean build-web dev-web dev

build-web:
	cd web && npm run build

build: build-web
	rm -rf cmd/router/static
	cp -r web/dist cmd/router/static
	go build -o bin/claude-router ./cmd/router
	go build -o bin/cr ./cmd/cr

run: build
	./bin/claude-router

dev-web:
	cd web && npm run dev

dev: dev-web

test:
	go test ./... -v -count=1

clean:
	rm -rf bin/ logs/ cmd/router/static
