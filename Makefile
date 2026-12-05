.PHONY: build install test testacc vet fmt generate

build:
	go build ./...

install:
	go install .

test:
	go test ./...

# Acceptance tests need a running Multica server and MULTICA_* variables set.
testacc:
	TF_ACC=1 go test ./... -v -timeout 120m

vet:
	go vet ./...

fmt:
	gofmt -s -w .

generate:
	go generate ./...
