#!/usr/bin/env sh
# Prints the docs directory of the passkeys version this application builds with.
# Run it from the application's root.
set -eu

dir=$(go list -m -f '{{.Dir}}' github.com/sanlilab/laravel-go-auth/passkeys 2>/dev/null) || {
	echo "passkeys module not found; add it with \`go get github.com/sanlilab/laravel-go-auth/passkeys\`" >&2
	exit 1
}
if [ -z "$dir" ]; then
	go mod download github.com/sanlilab/laravel-go-auth/passkeys
	dir=$(go list -m -f '{{.Dir}}' github.com/sanlilab/laravel-go-auth/passkeys)
fi

echo "$dir/docs"
