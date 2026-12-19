#!/bin/sh
set -eu

cd "$(dirname "$0")"
exec go tool golangci-lint run --config .golang-ci.yml "$@"
