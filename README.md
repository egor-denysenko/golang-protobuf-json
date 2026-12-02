# JSON vs Protobuf in Go: a benchmark comparison

Measured comparison of JSON and Protobuf serialization in Go — CPU
(marshal / unmarshal / round-trip ns/op and MB/s), memory (B/op,
allocs/op, GC garbage rate) and wire size (raw + gzip) — across
**9 codecs** and **5 real-world-shaped payloads**, from a 155-byte event
to a 134 KB batch.

> **Reference machine for the numbers below:** Raspberry Pi 4 Model B
> (4× Arm Cortex-A72), Go 1.27.4, linux/arm64. Absolute numbers will be
> several× faster on a modern server CPU; the *ratios* are the result.
> Re-run on your own hardware/architecture before deciding — see
> [Reproduce](#reproduce). Full generated tables: [RESULTS.md](RESULTS.md);
> raw `go test -bench` output: [results/bench.txt](results/bench.txt).

![Round-trip speedup vs stdlib JSON](charts/speedup.svg)

## TL;DR

- **"Protobuf is faster than JSON" is not automatic in Go.** With the
  *official* `google.golang.org/protobuf` runtime, round-trips were
  **slower than the fastest JSON library (goccy) in 4 of 5 scenarios**
  (e.g. MediumOrder: protobuf 31,355 ns vs goccy 21,674 ns). The format
  is cheaper; the reflection-based implementation gives much of it back.
- **vtprotobuf (code-generated Protobuf) is the outright winner**:
  fastest round-trip in 4/5 scenarios, **3.2–15× faster than stdlib JSON
  and ~2× faster than goccy**, with a flat **2 allocs/op** to marshal
  anything. If you adopt Protobuf in Go for performance, adopt
  vtprotobuf (or pooled buffers) with it — with a reused output buffer
  marshal drops to **0 allocs** and roughly halves again
  (SmallEvent 677 ns vs 1,372 ns).
- **Numeric-heavy payloads are Protobuf's blowout**: telemetry
  round-trip is **15–16× faster** than stdlib JSON and ~6.5× faster
  than the best JSON library. Parsing/formatting float text dominates
  JSON; packed binary scalars are nearly a `memcpy`.
- **Wire size: Protobuf is 50–93% of JSON raw** — but the advantage is
  payload-dependent (string-heavy logs: only 7% smaller) and **gzip
  largely erases it**: for the 500-event batch, gzipped JSON (22,073 B)
  is actually *smaller* than gzipped Protobuf (24,575 B), because
  repeated JSON field names compress to almost nothing.
- **Among JSON libraries, `goccy/go-json` is the drop-in speed pick**
  (2.1–2.7× stdlib round-trip, 2 marshal allocs everywhere).
  `encoding/json/v2` (new in Go 1.27) is only ~1.1–1.2× stdlib here.
  Code-generated `easyjson` no longer beats the best reflection
  libraries on these shapes.
- **protojson is for debugging/transcoding, never a hot path**:
  2–5× slower than stdlib JSON with 3–8× the allocations.
- **Memory**: decoding allocates roughly the same object graph in every
  codec (LargeBatch: ~5,870 allocs to build 500 events). Format choice
  mainly changes *marshal* garbage and CPU — it does not make the
  decoded structs cheaper.

## Reproduce

```bash
go test ./... -count=1                                   # correctness: 45 round-trips + interop
go run ./cmd/report -out RESULTS.md                       # aggregated tables (this README's data)
go run ./cmd/charts                                       # regenerate charts/*.svg from RESULTS.md
go test ./bench/ -bench=. -benchmem -benchtime=1s -count=3  # full native benchmarks
go test ./bench/ -bench='BenchmarkMarshal/MediumOrder' -benchmem  # one cell
go test ./bench/ -run TestWireSizes -v                    # wire sizes only
make bench        # full suite -> results/bench.txt   (see Makefile)
```

Generated code (protobuf, vtprotobuf, easyjson) is committed, so the
benchmarks run without `protoc`. To regenerate after editing
`proto/bench.proto`, see `scripts/gen.sh`.

## What's being measured

### Codecs (9)

| Codec | Module | Impl. approach |
|---|---|---|
| `stdjson` | `encoding/json` (stdlib) | reflection |
| `jsonv2` | `encoding/json/v2` (stdlib, Go 1.27) | reflection (rewritten) |
| `goccy` | `github.com/goccy/go-json` v0.12.0 | reflection + cached encoders |
| `sonic` | `github.com/bytedance/sonic` v1.15.5 | JIT/asm-accelerated |
| `segmentio` | `github.com/segmentio/encoding/json` v0.5.4 | reflection + asm helpers |
| `easyjson` | `github.com/mailru/easyjson` v0.9.2 | code generation |
| `protobuf` | `google.golang.org/protobuf` v1.36.12 | reflection (official) |
| `vtprotobuf` | `github.com/planetscale/vtprotobuf` v0.6.0 | code generation |
| `protojson` | `google.golang.org/protobuf/encoding/protojson` | reflection, JSON output |

Deliberately excluded: `gogo/protobuf` and `json-iterator` (both
unmaintained), and `github.com/golang/protobuf` v1 (a shim over the
official runtime, so identical performance). MessagePack/CBOR/etc. are
out of scope.

### Scenarios (5) — same logical data in both formats

Defined once in `proto/bench.proto`, mirrored field-for-field as Go
structs in `internal/model/`, generated deterministically
(`internal/model/datasets.go`, fixed seed).

| Scenario | Real-world shape | JSON size |
|---|---|--:|
| `SmallEvent` | analytics/Kafka/API event, 10 fields, 3-entry map | 267 B |
| `MediumOrder` | nested REST resource: order + customer + 5 items, maps/tags | 968 B |
| `LargeBatch` | list API / bulk import: 500 × SmallEvent | 134,400 B |
| `Telemetry` | IoT time series: 2,000 float64 + 2,000 int64 + 2,000 float32 | 51,470 B |
| `LogEntry` | structured log: long strings, stack trace, 20-entry map | 1,895 B |

### Method

- Two independent harnesses over one scenario/codec registry
  (`internal/codecs`): native `go test -bench -benchmem`
  (`bench/bench_test.go`, 149 benchmarks incl. a parallel-marshal set)
  and `cmd/report`, which calibrates each cell to ~300 ms, takes the min
  of 3 runs, and derives B/op + allocs/op from `runtime.MemStats`
  deltas. Spot cells agree within ~5% and no ranking differs between
  the two.
- Every benchmark first round-trips once (a codec that encodes garbage
  fails before timing); correctness is additionally asserted for all
  45 scenario×codec pairs in `TestRoundTrip`, plus official↔vtprotobuf
  byte interop.
- Decoded/encoded results are sunk to a package-level variable so the
  compiler cannot elide the work.
## Results

### Wire size

| Scenario | JSON B | Protobuf B | Proto/JSON | JSON gzip B | Proto gzip B | ProtoJSON B |
|---|--:|--:|--:|--:|--:|--:|
| SmallEvent | 267 | 155 | 58% | 217 | 180 | 274 |
| MediumOrder | 968 | 481 | 50% | 515 | 412 | 985 |
| LargeBatch | 134,400 | 78,836 | 59% | 22,073 | 24,575 | 135,270 |
| Telemetry | 51,470 | 36,039 | 70% | 14,388 | 14,390 | 55,466 |
| LogEntry | 1,895 | 1,766 | 93% | 747 | 765 | 1,894 |

Where Protobuf saves bytes: field names become 1-byte tags, integers
become varints, and repeated scalars are packed. Where it doesn't:
string *content* costs the same in both formats — LogEntry is mostly
string bytes, so Protobuf saves only the JSON syntax (7%). Two
compression lessons:

1. gzip closes the gap and sometimes reverses it. Repeated JSON field
   names are exactly what LZ77 eats, so the batch gzips *smaller* than
   Protobuf; telemetry is a tie (14,388 vs 14,390 B) since compressed
   size tracks information entropy, not encoding verbosity. If you
   already compress on the wire, bandwidth alone is a weak argument
   for Protobuf on repetitive/numeric data — but you still pay the
   gzip CPU and the uncompressed size in memory.
2. Don't gzip tiny messages: compressed SmallEvent Protobuf (180 B) is
   larger than raw (155 B); headers and framing dominate.

![Wire size, raw and gzipped](charts/wire-size.svg)

### CPU — round-trip (marshal + unmarshal), ns/op, lower is better

| Codec | SmallEvent | MediumOrder | LargeBatch | Telemetry | LogEntry |
|---|--:|--:|--:|--:|--:|
| stdjson | 19,452 | 59,397 | 8,279,378 | 3,322,280 | 75,603 |
| jsonv2 | 17,065 | 52,066 | 7,214,966 | 2,946,725 | 61,073 |
| goccy | 7,205 | 21,674 | 3,337,249 | 1,365,514 | 35,169 |
| sonic | 9,596 | 29,679 | 4,136,720 | 1,396,841 | 31,416 |
| segmentio | 15,529 | 33,106 | 6,180,264 | 1,669,104 | 60,285 |
| easyjson | 9,429 | 27,989 | 3,526,563 | 2,244,744 | 40,647 |
| protobuf | 11,830 | 31,355 | 5,490,146 | **205,896** | 65,461 |
| vtprotobuf | **3,501** | **11,570** | **1,873,432** | 219,273 | **23,524** |
| protojson | 44,922 | 168,228 | 22,848,754 | 9,984,673 | 144,852 |

![Round-trip time by scenario and codec](charts/roundtrip.svg)

As speedups vs stdlib JSON (round-trip):

| Codec | SmallEvent | MediumOrder | LargeBatch | Telemetry | LogEntry |
|---|--:|--:|--:|--:|--:|
| jsonv2 | 1.1x | 1.1x | 1.1x | 1.1x | 1.2x |
| goccy | 2.7x | 2.7x | 2.5x | 2.4x | 2.1x |
| sonic | 2.0x | 2.0x | 2.0x | 2.4x | 2.4x |
| segmentio | 1.3x | 1.8x | 1.3x | 2.0x | 1.3x |
| easyjson | 2.1x | 2.1x | 2.3x | 1.5x | 1.9x |
| protobuf (official) | 1.6x | 1.9x | 1.5x | **16.1x** | 1.2x |
| vtprotobuf | **5.6x** | **5.1x** | **4.4x** | 15.2x | **3.2x** |
| protojson | 0.4x | 0.4x | 0.4x | 0.3x | 0.5x |

Marshal and unmarshal individually (ns/op) — note unmarshal is the
expensive direction for everyone (parsing + allocating the object
graph), roughly 1.7–2× marshal:

| Codec | Marshal: Small / Medium / Batch / Telem. / Log | Unmarshal: Small / Medium / Batch / Telem. / Log |
|---|---|---|
| stdjson | 6,318 / 18,069 / 2,830,473 / 974,259 / 23,840 | 10,064 / 35,784 / 4,855,328 / 2,199,936 / 45,761 |
| jsonv2 | 5,410 / 16,430 / 2,532,860 / 970,968 / 18,903 | 8,543 / 30,776 / 4,342,529 / 1,844,614 / 37,773 |
| goccy | 2,169 / 5,487 / 956,912 / 769,641 / 9,850 | 3,633 / 13,010 / 2,066,178 / 544,812 / 21,315 |
| sonic | 4,118 / 13,383 / 2,087,591 / 857,283 / 13,511 | 4,511 / 14,894 / 2,056,090 / 554,553 / 14,787 |
| segmentio | 2,722 / 7,815 / 1,792,302 / 765,868 / 18,139 | 12,282 / 21,393 / 4,850,749 / 840,810 / 38,542 |
| easyjson | 3,840 / 8,988 / 1,042,331 / 811,817 / 15,037 | 4,885 / 17,480 / 2,456,461 / 1,398,841 / 22,341 |
| protobuf | 4,610 / 10,679 / 2,255,967 / 88,730 / 24,009 | 6,538 / 18,474 / 3,261,631 / 110,801 / 37,960 |
| vtprotobuf | 1,246 / 2,896 / 554,040 / 103,494 / 6,534 | 2,309 / 8,506 / 1,284,639 / 127,173 / 16,597 |
| protojson | 15,976 / 57,059 / 9,596,127 / 2,507,452 / 55,964 | 25,423 / 101,358 / 12,955,395 / 7,368,762 / 78,113 |

Per-scenario reading:

- **SmallEvent (267 B)** — fixed per-call overhead dominates; per-byte
  efficiency is almost irrelevant. vtprotobuf round-trips in 3.5 µs;
  stdlib JSON needs 19 µs. At this size a Kafka/RPC system doing
  100k round-trips/s spends ~0.35 cores serializing with vtprotobuf vs ~1.9
  cores with stdlib JSON (on this slow CPU; scale down on a server,
  ratio stays).
- **MediumOrder (~1 KB)** — the most common API shape. Official
  protobuf (31 µs) *loses* to goccy JSON (22 µs): the single most
  counter-intuitive result here. vtprotobuf (12 µs) restores the
  expected outcome. Reflection walking nested message descriptors
  costs more than writing the extra JSON bytes.
- **LargeBatch (134 KB)** — everyone is dominated by building 500
  objects. vtprotobuf still leads (1.9 ms vs 3.3 ms goccy, 8.3 ms
  stdlib). Absolute gaps grow linearly with payload — codec choice
  matters *more*, not less, as messages grow.
- **Telemetry (numeric)** — Protobuf's home turf. Official protobuf
  marshals 6,000 scalars in 89 µs (406 MB/s): packed repeated fields
  are bulk-copied. JSON must format/parse 6,000 decimal numbers
  (975 µs marshal, 2.2 ms unmarshal with stdlib). It's the only
  scenario where official protobuf beats vtprotobuf (bulk copy in the
  reflection path vs vtprotobuf's per-element loop).
- **LogEntry (string/map-heavy)** — the narrowest Protobuf win: wire
  is only 7% smaller and string copying dominates both sides. Official
  protobuf (65 µs) loses to sonic (31 µs) and goccy (35 µs); its
  82 marshal allocs for a 20-entry map show in the profile.
  vtprotobuf (24 µs) still wins, but by the smallest margin (3.2×
  vs stdlib).

Concurrency: parallel marshal (`BenchmarkMarshalParallel`, MediumOrder,
4 cores) preserves the ranking — vtprotobuf 1,956 ns/op effective,
goccy 3,091, stdlib 6,256 — i.e. all scale sub-linearly; no codec here
has a global-lock cliff.
### Memory — allocations and garbage

![Heap allocations per marshal call](charts/memory-allocs.svg)

Marshal allocations per call (allocs/op). Two codecs hold a flat line
at 2 regardless of payload size (pre-sized output buffer); the
official protobuf runtime allocates per nested message/map entry:

| Codec | SmallEvent | MediumOrder | LargeBatch | Telemetry | LogEntry |
|---|--:|--:|--:|--:|--:|
| stdjson | 7 | 10 | 2,503 | 2 | 24 |
| jsonv2 | 4 | 4 | 1,003 | 2 | 4 |
| goccy | 2 | 2 | 2 | 2 | 2 |
| sonic | 4 | 4 | 505 | 3 | 4 |
| segmentio | 5 | 8 | 1,502 | 2 | 22 |
| easyjson | 6 | 8 | 18 | 13 | 8 |
| protobuf | 14 | 26 | 6,002 | 2 | 82 |
| vtprotobuf | 2 | 2 | 2 | 2 | 2 |
| protojson | 38 | 119 | 14,671 | 4,036 | 155 |

Unmarshal is a different story: allocation *count* is set by the data
model, not the format (LargeBatch ≈ 5,870 allocs everywhere — 500
events, their maps and strings), and bytes allocated are ~1–3× the
wire size for all codecs. The exceptions tell you where each library
burns memory:

- `segmentio` unmarshal allocates 5,192 B to decode a 267 B event and
  2.6 MB for the 134 KB batch (~19× wire) — avoid it on decode-heavy
  map/batch paths (arm64 result; verify on your arch).
- `protobuf` marshal of the batch writes 178 KB of garbage to emit
  79 KB on the wire (6,002 allocs); vtprotobuf writes 82 KB in 2
  allocs, and **0 allocs / 24 B sink overhead with a reused buffer**
  (`BenchmarkMarshalVTReuseBuf`) — the single biggest memory lever in
  this whole study. No JSON library here offers an equivalent
  sized-buffer API.
- Protobuf decoding Telemetry allocates 41 KB (essentially the three
  output slices) vs 103–141 KB for the JSON decoders.

What this costs at rate — heap garbage the GC must reclaim and CPU
spent, per 10,000 round-trips/second (derived from the tables above;
this machine):

| Scenario @10k RT/s | stdjson | goccy | protobuf | vtprotobuf |
|---|---|---|---|---|
| SmallEvent | 9 MB/s, 0.19 cores | 9 MB/s, 0.07 cores | 12 MB/s, 0.12 cores | 8 MB/s, 0.04 cores |
| MediumOrder | 24 MB/s, 0.59 cores | 25 MB/s, 0.22 cores | 31 MB/s, 0.31 cores | 23 MB/s, 0.12 cores |
| LogEntry | 68 MB/s, 0.76 cores | 62 MB/s, 0.35 cores | 85 MB/s, 0.65 cores | 60 MB/s, 0.24 cores |
| Telemetry | 2.0 GB/s, 33 cores | 1.6 GB/s, 14 cores | 0.82 GB/s, 2.1 cores | 0.82 GB/s, 2.2 cores |

(10k RT/s of LargeBatch would need 19–83 cores — that workload is
decode-bound no matter what; budget it as ~270 events/ms/core
round-trip (~390/ms decode-only) with the best codec.)

### How it scales with payload size

- **≤ ~300 B:** constant factors rule. Choose by per-call overhead
  (allocations, reflection setup), not format theory. Codegen wins.
- **~1 KB, object-shaped:** implementation > format. A good JSON
  library beats reflection-based Protobuf; codegen Protobuf beats
  everything.
- **≥ 50 KB or numeric arrays:** per-byte costs rule. JSON's number
  formatting caps it at ~25–95 MB/s here; packed Protobuf runs at
  280–410 MB/s (761 MB/s marshal-only with a reused buffer). Gap widens with size and numeric density.
- **String-dominated at any size:** the formats converge (both are
  mostly `memcpy` of the same bytes); expect ≤ 3× CPU and < 10% size
  difference, and decide on other grounds (schema, readability).

## Decision guide

| Situation | Pick | Why (measured) |
|---|---|---|
| Public/browser-facing HTTP API | JSON (`stdjson` or `goccy`) | debuggability and ecosystem; JSON is the native client format |
| Internal JSON service, want a free 2–3× | `goccy/go-json` | drop-in API, 2.1–2.7× round-trip, 2 marshal allocs |
| Internal RPC/events, CPU-bound | Protobuf + **vtprotobuf** | 2× over best JSON, 5× over stdlib; official runtime alone does *not* deliver this |
| Numeric/telemetry/streaming data | Protobuf (either runtime) | 6–16× over JSON; packed scalars |
| Bandwidth-bound, uncompressed | Protobuf | 50–70% of JSON size on structured data |
| Bandwidth-bound, already gzip/zstd | either | compressed sizes within ~10%, JSON sometimes smaller |
| Logs you must read by eye | JSON | Protobuf saves only 7% here anyway |
| Debugging/printing a proto | `protojson` | correct tool — just never on a hot path (0.3–0.5× stdlib speed) |
| Schema evolution across many services/languages | Protobuf | not a perf argument: field-number discipline, unknown-field tolerance, codegen in every language |

Non-performance factors that usually dominate the format decision:
human readability and `curl`-ability (JSON), schema registry and
backward/forward compatibility discipline (Protobuf), presence
semantics (proto3 zero-value ambiguity vs JSON `null`/absent),
streaming/partial parsing (JSON `Decoder` vs length-delimited proto),
and the build complexity of a `protoc` pipeline.

## Fairness notes & caveats

Choices that **favour JSON** (results are conservative for Protobuf):

1. Enums are numeric in JSON, timestamps are int64 epoch-ms. Typical
   JSON APIs send `"PAID"` and `"2025-01-01T00:00:00Z"`, which are
   larger and slower to parse than what was measured.
2. Telemetry floats are rounded to 3 decimals. Full-precision float64
   JSON (`20.1234567890123`) would be bigger and slower; Protobuf is
   unaffected.
3. No sparse payloads: every field is populated. Protobuf omits
   zero-valued fields on the wire (and JSON here uses no `omitempty`),
   so mostly-empty messages would favour Protobuf more.

Choices/limitations affecting both:

4. Marshal inputs are the *same cached value* each iteration (warm
   encoder caches — realistic for a server encoding the same types,
   flattering to caching libraries on first-sight types). Unmarshal
   always builds fresh values.
5. In-memory `[]byte` only: no sockets, no `json.Decoder` streaming,
   no gRPC framing. Add network/syscall costs equally to both.
6. `sonic` and `segmentio` use architecture-specific acceleration;
   their relative standing on amd64 will differ (sonic in particular
   is usually stronger there). **Re-run on your deployment arch.**
7. One small Arm machine, min-of-3 × ~300 ms cells: ratios are stable,
   but treat any < 20% difference as a tie. `make bench` runs the
   fuller `-count=3 -benchtime=1s` suite for `benchstat`.
8. easyjson runs on an isolated copy of the model
   (`internal/easymodel`): its generated `MarshalJSON` methods would
   otherwise make every other JSON library delegate to it, corrupting
   the comparison.

## Repository layout

```
proto/bench.proto          schema: the 5 scenarios (single source of truth)
gen/pb/                    generated protobuf + vtprotobuf code (committed)
internal/model/            Go structs for JSON, deterministic datasets, ->pb converters
internal/easymodel/        isolated model copy + easyjson generated code
internal/codecs/           scenario x codec registry shared by all harnesses
bench/                     native benchmarks + correctness/size tests
cmd/report/                calibrated runner that emits RESULTS.md
cmd/charts/                renders charts/*.svg from RESULTS.md (stdlib only)
charts/                    generated SVG charts embedded in this README
scripts/gen.sh             protoc + plugins + easyjson regeneration
RESULTS.md                 generated tables for the reference machine
results/bench.txt          raw go test -bench output for the reference machine
```

Library versions are pinned in `go.mod`; the exact set measured is
recorded in the header of [RESULTS.md](RESULTS.md).


