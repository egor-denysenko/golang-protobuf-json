#!/usr/bin/env bash
# Regenerate protobuf (official + vtprotobuf) and easyjson code.
# Generated files are committed, so this is only needed after schema changes.
set -euo pipefail
cd "$(dirname "$0")/.."

PROTOC="${PROTOC:-protoc}"
command -v "$PROTOC" >/dev/null || {
  echo "protoc not found. Install it, or e.g.:" >&2
  echo "  curl -sL -o /tmp/protoc.zip https://github.com/protocolbuffers/protobuf/releases/download/v29.3/protoc-29.3-linux-\$(uname -m | sed 's/aarch64/aarch_64/;s/x86_64/x86_64/').zip" >&2
  echo "  unzip -o /tmp/protoc.zip -d /tmp/protoc && PROTOC=/tmp/protoc/bin/protoc $0" >&2
  exit 1
}
for tool in protoc-gen-go protoc-gen-go-vtproto easyjson; do
  command -v "$tool" >/dev/null || {
    case $tool in
      protoc-gen-go)         go install google.golang.org/protobuf/cmd/protoc-gen-go@latest ;;
      protoc-gen-go-vtproto) go install github.com/planetscale/vtprotobuf/cmd/protoc-gen-go-vtproto@latest ;;
      easyjson)              go install github.com/mailru/easyjson/easyjson@latest ;;
    esac
  }
done
export PATH="$(go env GOPATH)/bin:$PATH"

mkdir -p gen/pb
"$PROTOC" -I proto \
  --go_out=gen/pb --go_opt=paths=source_relative \
  --go-vtproto_out=gen/pb --go-vtproto_opt=paths=source_relative \
  --go-vtproto_opt=features=marshal+unmarshal+size+clone+equal \
  proto/bench.proto
mv gen/pb/bench.pb.go gen/pb/bench_vtproto.pb.go gen/pb/ 2>/dev/null || true
# source_relative puts files next to the .proto path inside --*_out; flatten if nested.
find gen -name '*.pb.go' -path '*proto*' -exec mv {} gen/pb/ \; 2>/dev/null || true

easyjson -all -no_std_marshalers=false internal/easymodel/model.go
echo "generated: $(ls gen/pb/) internal/easymodel/model_easyjson.go"
