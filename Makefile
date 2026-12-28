.PHONY: verify build fmt vet lint test vuln openapi web web-install run

# The repo's one gate, as CI runs it: Go build, format, vet, lint, tests and known vulnerabilities, then the UI's
# lint, typecheck, tests, build and size check.
verify: fmt build vet lint test vuln web

# Named, not ./..., so web/node_modules (which can carry stray Go files) stays out.
PKGS := ./cmd/... ./internal/... ./web

build:
	go build $(PKGS)

fmt:
	@out="$$(gofmt -l cmd internal web/embed.go)"; if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

vet:
	go vet $(PKGS)

lint:
	golangci-lint run $(PKGS)

test:
	go test $(PKGS)

vuln:
	go run golang.org/x/vuln/cmd/govulncheck@latest $(PKGS)

# openapi.yaml is generated from the code; the UI's client types are generated from it.
openapi:
	go run ./cmd/travel-goggles openapi > openapi.yaml
	npm --prefix web run generate

web-install:
	npm --prefix web ci --include=dev

web: web-install
	npm --prefix web run lint
	npm --prefix web run typecheck
	npm --prefix web test
	npm --prefix web run build

run: web
	go run ./cmd/travel-goggles
