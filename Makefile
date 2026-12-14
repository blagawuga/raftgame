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

# The exercises live in their own dependency-free module so the game's
# `go test ./...` never trips over intentionally failing stubs.
levels-build:
	cd levels && go build ./... && go vet ./...

# Prove every shipped level is solvable, without touching the working tree.
levels-verify:
	@set -e; tmp=$$(mktemp -d); trap 'rm -rf "$$tmp"' EXIT; \
	cp -a levels "$$tmp/levels"; \
	for sol in levels/solutions/*/; do \
	  slug=$$(basename "$$sol"); \
	  cp "levels/solutions/$$slug/exercise.go" "$$tmp/levels/$$slug/exercise.go"; \
	  ( cd "$$tmp/levels/$$slug" && go test -race -count=1 -timeout 180s . ); \
	  echo "ok $$slug"; \
	done
