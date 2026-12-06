#!/usr/bin/env sh
set -eu

golangci-lint config verify

gofmt -w *.go cmd internal schemas tests
go run ./cmd/testorder -fix

golangci-lint run --config .golangci.yml --enable-only=wsl_v5 --fix ./...

gofmt -w *.go cmd internal schemas tests
printf '%s\n' 'Arquivos Go formatados.'
