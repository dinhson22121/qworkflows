STATICCHECK = go run honnef.co/go/tools/cmd/staticcheck@v0.8.2
COVERAGE_MIN = 80

.PHONY: fmt vet staticcheck test jstest check build

fmt:
	@test -z "$$(gofmt -l .)" || (gofmt -l . && exit 1)

vet:
	go vet ./...

staticcheck:
	$(STATICCHECK) ./...

test:
	go test -race -coverpkg=./internal/... -coverprofile=coverage.out ./...
	@go tool cover -func=coverage.out | awk -v min=$(COVERAGE_MIN) '/^total:/ {gsub("%","",$$3); if ($$3+0 < min) {print "coverage " $$3 "% below " min "%"; exit 1} else {print "coverage " $$3 "%"}}'

jstest:
	node --test tests/js/*.test.mjs

check: fmt vet staticcheck test jstest

build:
	go build -o bin/qworkflows ./cmd/qworkflows
