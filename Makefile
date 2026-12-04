BINARY := myshell.exe
LDFLAGS := -s -w

.PHONY: build test race bench vet clean

build:
	go build -ldflags="$(LDFLAGS)" -o $(BINARY) .

test:
	go test -v ./...

race:
	CGO_ENABLED=1 go test -race -v ./...

bench:
	go test -bench=. -benchmem ./...

vet:
	go vet ./...

clean:
	rm -f $(BINARY)
