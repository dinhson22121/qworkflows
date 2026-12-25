STATICCHECK = go run honnef.co/go/tools/cmd/staticcheck@v0.8.2
COVERAGE_MIN = 80
VERSION ?=
LDFLAGS = -s -w -X main.version=$(VERSION)
PLATFORMS = darwin-arm64 darwin-amd64 linux-arm64 linux-amd64

.PHONY: fmt vet staticcheck test jstest check build dist

fmt:
	@test -z "$$(gofmt -l .)" || (gofmt -l . && exit 1)

vet:
	go vet ./...

staticcheck:
	$(STATICCHECK) ./...

test:
	go test -race -timeout 20m -coverpkg=./internal/... -coverprofile=coverage.out ./...
	@go tool cover -func=coverage.out | awk -v min=$(COVERAGE_MIN) '/^total:/ {gsub("%","",$$3); if ($$3+0 < min) {print "coverage " $$3 "% below " min "%"; exit 1} else {print "coverage " $$3 "%"}}'

jstest:
	node --test tests/js/*.test.mjs

check: fmt vet staticcheck test jstest

build:
	go build -ldflags "$(LDFLAGS)" -o bin/qworkflows ./cmd/qworkflows

dist:
	rm -rf dist && mkdir -p dist
	@set -e; for platform in $(PLATFORMS); do \
		name=qworkflows-$$platform; \
		CGO_ENABLED=0 GOOS=$${platform%-*} GOARCH=$${platform#*-} go build -trimpath -ldflags "$(LDFLAGS)" -o dist/$$name/qworkflows ./cmd/qworkflows; \
		tar -C dist/$$name -czf dist/$$name.tar.gz qworkflows; \
		rm -r dist/$$name; \
	done
	cd dist && shasum -a 256 *.tar.gz > checksums.txt
