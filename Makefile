VERSION := $(shell git describe --tags --abbrev=0 2>/dev/null || echo "0.0.0")
COMMIT_HASH := $(or $(CI_COMMIT_SHA),$(shell git rev-parse --short HEAD))
BRANCH_NAME := $(or $(CI_COMMIT_REF_NAME),$(shell git rev-parse --abbrev-ref HEAD))
RELEASE_IDENTIFIER := $(VERSION)-$(COMMIT_HASH)

#  Directory structure
# ----------------------------------------
DIR_DIST          := ./dist

DIR_SCRIPTS       := ./scripts


#  Utility functions
# ----------------------------------------
check_var := @if [ -z "$$$(1)" ]; then echo "Error: Environment variable $1 is not set"; exit 1; fi


#  Targets
# ----------------------------------------
.PHONY: all
all: pre build

.PHONY: clean
clean:
	rm -rf $(DIR_DIST)
	cd $(DIR_APP_WEB) && npm run clean

.PHONY: pre
pre: env
  # Unsetting NODE_ENV because, if set to production, devDependencies are skipped.
	unset NODE_ENV && npm ci

.PHONY: build
build: $(DIR_DIST)
	go build -o $(DIR_DIST)/ ./...

$(DIR_DIST):
	mkdir -p $@

.PHONY: emacs-check
emacs-check:
	scripts/emacs-check

.NOTPARALLEL:
