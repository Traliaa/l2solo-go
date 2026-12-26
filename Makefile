.PHONY: web build check linux
web:
	cd web && npm ci --no-audit && npm run build
build: web
	go build -o bin/l2solo ./cmd/l2solo
check: build
	go fmt ./...
	go vet ./...
	go test ./...
	go test -race ./...
	golangci-lint run
linux:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOAMD64=v1 go build -o bin/l2solo-linux-amd64 ./cmd/l2solo
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o bin/l2solo-linux-arm64 ./cmd/l2solo

.PHONY: start
start:
	@sh scripts/start.sh

.PHONY: game
game: build
	@sh scripts/game.sh

CT0_DATAPACK ?= ../ct0-data-full-0.1.27
.PHONY: ct0-check interlude
ct0-check:
	CT0_DATAPACK="$(CT0_DATAPACK)" go run ./cmd/ct0check
interlude: build
	CT0_DATAPACK="$(CT0_DATAPACK)" GAME_LISTEN="$${GAME_LISTEN:-127.0.0.1:7777}" bin/l2solo login-server
