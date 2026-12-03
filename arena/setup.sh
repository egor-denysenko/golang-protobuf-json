#!/bin/sh
# Recreate the patched protobuf-go tree used by this module.
# Pristine source: google.golang.org/protobuf v1.36.12 from the module cache
# (downloaded first if missing), patched with arena.patch.
# Result: ./third_party/protobuf (gitignored). Run once before building:
#
#   ./arena/setup.sh
#   cd arena && GOEXPERIMENT=arenas go test -bench=. -benchmem
#
# arena.patch comes from https://github.com/tillknuesting/protobuf
# (branch go-arena-experiment, experiments/go-arena).
set -eu
cd "$(dirname "$0")"
VERSION=v1.36.12
SRC="$(go env GOMODCACHE)/google.golang.org/protobuf@$VERSION"
if [ ! -d "$SRC" ]; then
  tmp="$(mktemp -d)"
  (cd "$tmp" && go mod init tmp >/dev/null 2>&1 && go get "google.golang.org/protobuf@$VERSION")
  rm -rf "$tmp"
fi
rm -rf third_party/protobuf
mkdir -p third_party
cp -a "$SRC" third_party/protobuf
chmod -R u+w third_party/protobuf
(cd third_party/protobuf && patch -p1 --no-backup-if-mismatch -s < ../../arena.patch)
grep -q UnmarshalArena third_party/protobuf/proto/arena_experiment.go || { echo "patch did not apply"; exit 1; }
echo "patched tree ready in arena/third_party/protobuf"
echo "build: (cd arena && GOEXPERIMENT=arenas go test -bench=. -benchmem)"
