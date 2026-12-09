.PHONY: all gen test bench bench-short report charts gif sizes sizes-compressed vet arena-setup arena-test arena-bench

all: vet test report charts

## Regenerate protobuf + vtprotobuf + easyjson code (needs protoc, see scripts/gen.sh)
gen:
	./scripts/gen.sh

vet:
	go vet ./...

## Correctness (round-trip equality x55, vt<->official interop, wire sizes)
test:
	go test ./... -count=1

sizes:
	go test ./bench/ -run TestWireSizes -v -count=1

## Wire sizes under gzip/zstd/s2/lz4/brotli -> results/wire-compression-amd64.txt
sizes-compressed:
	mkdir -p results
	go test ./bench/ -run TestWireSizesCompressed -v -count=1 | tee results/wire-compression-amd64.txt

## Full benchmark suite -> results/bench.txt (slow on small machines)
bench:
	mkdir -p results
	go test ./bench/ -bench=. -benchmem -benchtime=1s -count=3 -timeout=30m | tee results/bench.txt

## Quick smoke benchmark (indicative only)
bench-short:
	go test ./bench/ -bench=. -benchmem -benchtime=200ms -count=1 -timeout=15m

## Aggregated markdown tables -> RESULTS.md
report:
	go run ./cmd/report -out RESULTS.md -duration=300ms -runs=3

## Regenerate charts/*.svg from RESULTS.md
charts:
	go run ./cmd/charts

## Regenerate the LinkedIn animated GIF (requires Python Pillow)
gif:
	python3 assets/linkedin/make_gif.py

## Arena experiment (separate module in arena/, needs the patched tree)
arena-setup:
	./arena/setup.sh

arena-test: arena-setup
	cd arena && GOEXPERIMENT=arenas go test -count=1 .

arena-bench: arena-setup
	cd arena && GOEXPERIMENT=arenas go test -run '^$$' -bench=. -benchmem -benchtime=500ms -count=2 . | tee ../results/arena.txt
