.PHONY: build vet test test-integration lint run clean

build:
	go build -o bin/data-migrate ./cmd/data-migrate

vet:
	go vet ./...

test:
	go test ./...

test-integration:
	go test -tags=integration ./...

lint:
	golangci-lint run

run:
	go run ./cmd/data-migrate $(ARGS)

clean:
	rm -rf bin
