.PHONY: build frontend release package

build: frontend
	go build -o vodex ./cmd/vodex

frontend: web/node_modules/.package-lock.json
	cd web && npm run build

web/node_modules/.package-lock.json: web/package.json web/package-lock.json
	cd web && npm ci

release:
	./build.sh

package:
	./package.sh
