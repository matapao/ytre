#!/bin/sh
# Run from the repository root with DISTRIBUTION, the folder of a distribution with a domain for pages, and GATEWAY,
# the zone of its hub's control gateway (deploy's connector zone), passing any reviewed sw-*.js files to keep. The
# domain is its identity's, and its fly.toml says where the page host runs.
# Deploy only the printed directory. Its sibling sw-*.js is for the next build.
set -eu
umask 077
here=$(CDPATH="" cd "$(dirname "$0")" && pwd -P)
distribution=${DISTRIBUTION:?the folder of the distribution, such as distributions/webapps.sh}
pages=$(python3 -I installers/identity.py get pages "$distribution")
gateway=${GATEWAY:?the connector zone given to deploy, where the control gateway of the hub is}
if [ -z "$pages" ]; then
  echo 'This distribution has no domain for pages.' >&2
  exit 1
fi
work=$(mktemp -d "${TMPDIR:-/tmp}/ytre-pages.XXXXXXXX")
context="$work/context"

# Use a locally installed Go toolchain, without workspace replacements,
# build flags, credentials, VCS metadata or access to module registries. The
# modules are those already in the module cache, checked against go.sum.
modules=$(go env GOMODCACHE)
build_go() {
  env -i PATH="$PATH" HOME="$work" TMPDIR="$work" GOENV=off GOWORK=off GOMODCACHE="$modules" \
    GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off CGO_ENABLED=0 GOOS="${GOOS:-}" GOARCH="${GOARCH:-}" go "$@"
}
inputs=$(build_go list -mod=readonly -buildvcs=false -deps \
  -f '{{if not .Standard}}{{.ImportPath}}:{{join .EmbedFiles " "}}{{end}}' ./cmd/pagehost)
if [ "$inputs" != 'github.com/matapao/indre/x/reach:
github.com/matapao/ytre/internal/channel:client.js mlkem.js
github.com/matapao/ytre/internal/jsonutil:
github.com/matapao/ytre/internal/identity:ytre.json
github.com/matapao/ytre/internal/pagehost:address.js index.html keep-worker.js qr.js scan.js worker.js
github.com/matapao/ytre/cmd/pagehost:' ]; then
  echo 'Review changed page host dependencies and embedded files.' >&2
  exit 1
fi

# The page has the distribution's name, as its shells have it.
python3 -I installers/identity.py overlay "$work/overlay.json" "$distribution"
mkdir -p "$context/workers"
for worker in "$@"; do
  if [ ! -f "$worker" ] || [ -L "$worker" ]; then
    echo "$worker is not a file." >&2
    exit 1
  fi
  cp -- "$worker" "$context/workers/"
done
build_go build -overlay "$work/overlay.json" -mod=readonly -buildvcs=false -trimpath -o "$work/check" ./cmd/pagehost
(cd "$work" && ./check -export-worker -pages "$pages" -gateway "$gateway" -archive context/workers)
chmod 0555 "$context/workers"
if [ "$#" -gt 0 ]; then chmod 0444 "$context/workers/"sw-*.js; fi
GOOS=linux GOARCH=amd64 build_go build -overlay "$work/overlay.json" -mod=readonly -buildvcs=false -trimpath \
  -ldflags='-s -w -buildid=' -o "$context/pagehost" ./cmd/pagehost
chmod 0555 "$context/pagehost"
cp "$here/.dockerignore" "$distribution/fly.toml" "$context/"
python3 -I installers/identity.py fill "$here/Dockerfile" "$context/Dockerfile" "$distribution" GATEWAY="$gateway"
printf '%s\n' "$context"
