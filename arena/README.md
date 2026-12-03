# Arena experiment (separate module)

"What if Go's GC story were different?" This module benchmarks
[protobuf-go patched to decode into a runtime arena](https://github.com/tillknuesting/protobuf/tree/go-arena-experiment/experiments/go-arena)
(`GOEXPERIMENT=arenas`, `proto.UnmarshalArena` / `proto.MarshalArena`)
against the heap on this repo's five scenarios.

It is a **separate Go module** because the patched runtime occupies the
same import path (`google.golang.org/protobuf`) as the official one —
the two cannot coexist in one binary. `go.mod` replaces it with
`./third_party/protobuf`, a patched v1.36.12 tree recreated by
`setup.sh` from the module cache + `arena.patch` (same method as the
upstream experiment; the patched tree is gitignored).

```bash
./setup.sh                                  # once: build the patched tree
GOEXPERIMENT=arenas go test -count=1 .      # correctness (needs the experiment build)
GOEXPERIMENT=arenas go test -run '^$' -bench=. -benchmem -benchtime=500ms -count=2 .
```

Without `GOEXPERIMENT=arenas` the typed API does not exist and this
module's tests are excluded by build tag. **Not for production:** the
arena proposal ([golang/go#51317](https://go.dev/issue/51317)) is on
hold indefinitely, values die at `Arena.Free` (use-after-free by
design), and maps/slice backings still allocate on the heap. The
upstream experiment's full report — including why fewer allocations
did not mean less time — is in the
[go-arena README](https://github.com/tillknuesting/protobuf/blob/go-arena-experiment/experiments/go-arena/README.md).
Our scenario-level numbers are in the main README's arena section and
in `../results/arena.txt`.
