BINARY := myshell.exe
LDFLAGS := -s -w

.PHONY: build test race bench cover vet clean

build:
	go build -ldflags="$(LDFLAGS)" -o $(BINARY) .

test:
	go test -v ./...

race:
	CGO_ENABLED=1 go test -race -v ./...

bench:
	go test -bench=. -benchmem -run=NONE ./...

cover:
	go test -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out

vet:
	go vet ./...

clean:
	rm -f $(BINARY) coverage.out
