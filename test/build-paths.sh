#!/bin/sh
# Exercise the Makefile without formatting the caller's checkout.
set -eu
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
project="$tmp/project files"
mkdir -p "$project/cmd" "$project/examples"
cp Makefile go.mod go.sum "$project/"
mkdir -p "$project/tools/icepatch"
cp tools/icepatch/main.go tools/icepatch/source.json tools/icepatch/ice-urls.patch "$project/tools/icepatch/"
cd "$project"
unset GOIMPORTS GOFLAGS
export GOWORK=off
make tests

# Use gofmt as a local stand-in so the path checks need no tool download.
export GOPROXY=off
GOMODCACHE=$(go env GOMODCACHE)
export GOMODCACHE
export GOPATH="$tmp/go path"
mkdir -p "$GOPATH/bin"
ln -s "$(go env GOROOT)/bin/gofmt" "$GOPATH/bin/goimports"
mkdir -p out
printf 'package generated' >expected
cp expected out/generated.go
cp expected generated.pb.go
check_format() {
    printf 'package sample; var X=1\n' >"sample file.go"
    make format "$@"
    grep -qx 'var X = 1' "sample file.go"
    cmp expected out/generated.go
    cmp expected generated.pb.go
}
GOBIN='' check_format
mv "$GOPATH/bin" "$tmp/tool bin"
GOBIN="$tmp/tool bin" check_format
check_format GOIMPORTS="$tmp/tool bin/goimports"
