SHELL := /usr/bin/env bash

GO ?= go

.PHONY: benchmark fuzz race

race:
	$(GO) test -race ./...

fuzz:
	$(GO) test -run '^$$' -fuzz '^FuzzResourceAttributes$$' -fuzztime=10000x .
	$(GO) test -run '^$$' -fuzz '^FuzzConfiguration$$' -fuzztime=10000x .
	$(GO) test -run '^$$' -fuzz '^FuzzPropagationHeaders$$' -fuzztime=10000x ./propagation
	$(GO) test -run '^$$' -fuzz '^FuzzUntrustedMetadata$$' -fuzztime=10000x ./propagation

benchmark:
	$(GO) test -run '^$$' -bench . -benchtime=100ms ./...
