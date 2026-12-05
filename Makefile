BINARY := kilnix
PKG := ./cmd/kilnix

.PHONY: build run tidy clean fmt vet test

build:
	go build -o $(BINARY) $(PKG)

run:
	go run $(PKG) $(ARGS)

tidy:
	go mod tidy

fmt:
	gofmt -w .

vet:
	go vet ./...

test:
	go test ./...

clean:
	rm -f $(BINARY)
