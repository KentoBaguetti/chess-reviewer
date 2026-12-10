.PHONY: build test

build:
	npm ci --prefix web --prefer-offline --no-audit --no-fund
	npm run build --prefix web
	rm -rf cmd/chesslab/assets/dist
	mkdir -p cmd/chesslab/assets/dist/assets bin
	cp web/dist/index.html cmd/chesslab/assets/dist/
	cp -R web/dist/assets/. cmd/chesslab/assets/dist/assets/
	go build -trimpath -o bin/chesslab ./cmd/chesslab

test:
	go test -race ./...
	npm test --prefix web
	npm run typecheck --prefix web
