#!/usr/bin/env sh
# Prints the docs directory of the twofactor version this application builds with.
# Run it from the application's root.
set -eu

dir=$(go list -m -f '{{.Dir}}' github.com/sanlilab/laravel-go-auth/twofactor 2>/dev/null) || {
	echo "twofactor module not found; add it with \`go get github.com/sanlilab/laravel-go-auth/twofactor\`" >&2
	exit 1
}
if [ -z "$dir" ]; then
	go mod download github.com/sanlilab/laravel-go-auth/twofactor
	dir=$(go list -m -f '{{.Dir}}' github.com/sanlilab/laravel-go-auth/twofactor)
fi

echo "$dir/docs"
