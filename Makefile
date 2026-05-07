.PHONY: build run test clean lint docker-build docker-run

BINARY=epidebate
CMD=./cmd/epidebate

build:
	go build -o bin/$(BINARY) $(CMD)

run: build
	./bin/$(BINARY) serve

test:
	go test ./internal/... -v -race

test-cover:
	go test ./internal/... -coverprofile=coverage.out
	go tool cover -html=coverage.out -o coverage.html

clean:
	rm -rf bin/ coverage.out coverage.html

lint:
	golangci-lint run ./...

docker-build:
	docker build -t epidebate .

docker-run:
	docker-compose up -d

tidy:
	go mod tidy

fmt:
	gofmt -w .
	goimports -w .
