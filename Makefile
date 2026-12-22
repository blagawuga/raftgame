.PHONY: build test vet fmt clean install levels-build levels-verify tui

BINARY := bin/raftgame
PKG    := ./cmd/raftgame

build:
	@mkdir -p bin
	go build -trimpath -o $(BINARY) $(PKG)

test:
	go test ./... -race

vet:
	go vet ./...

fmt:
	gofmt -w .

clean:
	rm -rf bin

install:
	go install $(PKG)

# The exercises are embedded from internal/curriculum/testdata, which the go tool
# skips, so `go test ./...` never trips over intentionally failing stubs.
# This writes them out under bin/ (cleared by `make clean`) and compiles them.
levels-build:
	go run $(PKG) init bin/stubs
	cp -R internal/curriculum/testdata/levels/. bin/stubs/
	cd bin/stubs && go build ./... && go vet ./...

# Prove every shipped level fails as a stub and passes with its solution.
levels-verify:
	go test -count=1 -v -run TestEveryLevelIsSolvable ./internal/curriculum
