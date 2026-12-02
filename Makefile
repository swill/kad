# Standard operations for kad. Run `make help` for the list.

GO             ?= go
REMOTE         ?= origin
RELEASE_BRANCH ?= master
REPORT         := test/report/index.html

# Latest release tag, or v0.0.0 when there is none yet.
LATEST := $(shell git describe --tags --abbrev=0 --match 'v[0-9]*' 2>/dev/null || echo v0.0.0)

.DEFAULT_GOAL := help
.PHONY: help build test test-v update report fmt fmt-check vet tidy check clean \
        version next-version _next release push-release

help: ## List the targets
	@grep -E '^[a-zA-Z_-]+:.*## ' $(MAKEFILE_LIST) | \
		awk 'BEGIN {FS = ":.*## "}; {printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}'
	@echo
	@echo "  Releases: make release BUMP=patch|minor|major   or   make release VERSION=v1.2.3"
	@echo "            then: make push-release"

## ---- development

build: ## Compile every package
	$(GO) build ./...

test: ## Run every test (golden files, export formats, unit tests)
	$(GO) test -count=1 ./...

test-v: ## Run every test verbosely
	$(GO) test -count=1 -v ./...

update: ## Accept the current renders as the new golden files (review the report first)
	$(GO) test -count=1 ./test -run TestGolden -update
	@git status --short test/testdata/golden

report: ## Compare with the golden files and open the visual report
	-@$(GO) test -count=1 ./test -run TestGolden
	@echo "report: file://$(CURDIR)/$(REPORT)"
	@opener=$$(command -v xdg-open || command -v open || true); \
		if [ -n "$$opener" ]; then $$opener "$(REPORT)" >/dev/null 2>&1 & fi

fmt: ## Format the Go code
	gofmt -w .

fmt-check: ## Fail if any Go file is not formatted
	@out=$$(gofmt -l .); if [ -n "$$out" ]; then echo "not gofmt-ed:"; echo "$$out"; exit 1; fi

vet: ## Run go vet (unkeyed struct literals from the clipper API are ignored)
	$(GO) vet -composites=false ./...

tidy: ## Tidy go.mod and go.sum
	$(GO) mod tidy

check: fmt-check vet test ## Everything a release needs: formatting, vet and tests

clean: ## Remove the visual report
	rm -rf test/report

## ---- releases

version: ## Show the latest release tag
	@echo $(LATEST)

next-version: ## Show the tag a release would create (BUMP=patch by default)
	@$(MAKE) -s --no-print-directory _next

_next:
	@if [ -n "$(VERSION)" ]; then echo "$(VERSION)"; exit 0; fi; \
	echo "$(LATEST)" | sed 's/^v//' | awk -F. -v bump="$(or $(BUMP),patch)" '{ \
		if (bump == "major") { $$1++; $$2 = 0; $$3 = 0 } \
		else if (bump == "minor") { $$2++; $$3 = 0 } \
		else if (bump == "patch") { $$3++ } \
		else { print "BUMP must be patch, minor or major" > "/dev/stderr"; exit 1 } \
		printf "v%d.%d.%d\n", $$1, $$2, $$3 }'

release: ## Tag a release locally: clean tree, on the release branch, all checks passing
	@set -e; \
	tag=$$($(MAKE) -s --no-print-directory _next); \
	echo "$$tag" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$$' || \
		{ echo "'$$tag' is not a semantic version like v1.2.3"; exit 1; }; \
	if git rev-parse -q --verify "refs/tags/$$tag" >/dev/null; then echo "tag $$tag already exists"; exit 1; fi; \
	branch=$$(git rev-parse --abbrev-ref HEAD); \
	[ "$$branch" = "$(RELEASE_BRANCH)" ] || { echo "releases are tagged on $(RELEASE_BRANCH), not $$branch"; exit 1; }; \
	[ -z "$$(git status --porcelain)" ] || { echo "the working tree has uncommitted changes"; exit 1; }; \
	$(MAKE) -s --no-print-directory check; \
	git tag -a "$$tag" -m "Release $$tag"; \
	echo; echo "tagged $$tag on $$(git rev-parse --short HEAD) (previous: $(LATEST))"; \
	echo "publish it with: make push-release"

push-release: ## Push the latest release tag (and the release branch) to the remote
	@set -e; \
	tag=$(LATEST); \
	[ "$$tag" != "v0.0.0" ] || { echo "no release tag to push"; exit 1; }; \
	echo "pushing $(RELEASE_BRANCH) and $$tag to $(REMOTE)"; \
	git push $(REMOTE) $(RELEASE_BRANCH); \
	git push $(REMOTE) "$$tag"
