//go:build goexperiment.arenas

// Benchmarks: heap protobuf vs arena protobuf (patched runtime), on
// this repo's scenarios. Heap baselines run in the same binary/build
// as the arena variants for a fair comparison; the patch is inert on
// the heap path. Build with:
//
//	./setup.sh   (once)
//	GOEXPERIMENT=arenas go test -bench=. -benchmem -benchtime=500ms -count=2 .
//
// Arena safety rules observed throughout: decoded messages are touched
// (proto.Size walks the graph) only before Free, never retained past
// it, and each arena is used by a single goroutine.
package arena_test

import (
	"arena"
	"bytes"
	"testing"

	"google.golang.org/protobuf/proto"

	pb "github.com/tillknuesting/golang-protobuf-json/gen/pb"
	"github.com/tillknuesting/golang-protobuf-json/internal/codecs"
)

var sink int

func touch(m proto.Message) { sink += proto.Size(m) }

func wire(tb testing.TB, s *codecs.Scenario) []byte {
	tb.Helper()
	b, err := proto.MarshalOptions{Deterministic: true}.Marshal(s.PBVal)
	if err != nil {
		tb.Fatal(err)
	}
	return b
}

// newArenaMsg allocates the destination message itself in the arena
// (UnmarshalArena fills it; nested values then also come from the arena).
func newArenaMsg(a *arena.Arena, s *codecs.Scenario) proto.Message {
	switch s.Name {
	case "SmallEvent":
		return arena.New[pb.SmallEvent](a)
	case "MediumOrder":
		return arena.New[pb.MediumOrder](a)
	case "LargeBatch":
		return arena.New[pb.EventBatch](a)
	case "Telemetry":
		return arena.New[pb.Telemetry](a)
	case "LogEntry":
		return arena.New[pb.LogEntry](a)
	}
	panic(s.Name)
}

// --- correctness -----------------------------------------------------------

func TestArenaUnmarshalMatchesHeap(t *testing.T) {
	for _, s := range codecs.Scenarios() {
		t.Run(s.Name, func(t *testing.T) {
			w := wire(t, s)
			a := arena.NewArena()
			msg := newArenaMsg(a, s)
			if err := proto.UnmarshalArena(a, w, msg); err != nil {
				t.Fatal(err)
			}
			if !proto.Equal(msg, s.PBVal) {
				t.Fatalf("arena decode differs from source\n got: %v\nwant: %v", msg, s.PBVal)
			}
			got, err := proto.MarshalOptions{Deterministic: true}.Marshal(msg)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, w) {
				t.Fatal("re-marshal of arena message differs")
			}
			// MarshalArena output must equal heap Marshal output.
			arenaBytes, err := proto.MarshalArena(a, s.PBVal)
			if err != nil {
				t.Fatal(err)
			}
			heapInto := s.NewPBTarget()
			if err := proto.Unmarshal(arenaBytes, heapInto); err != nil {
				t.Fatalf("heap cannot read MarshalArena output: %v", err)
			}
			if !proto.Equal(heapInto, s.PBVal) {
				t.Fatal("MarshalArena round-trip mismatch")
			}
			a.Free() // msg and arenaBytes are dead from here on
		})
	}
}

func TestArenaUnmarshalInvalidInput(t *testing.T) {
	for _, s := range codecs.Scenarios() {
		w := wire(t, s)
		a := arena.NewArena()
		msg := newArenaMsg(a, s)
		if err := proto.UnmarshalArena(a, w[:len(w)/2], msg); err == nil {
			t.Fatalf("%s: truncated input decoded without error", s.Name)
		}
		a.Free()
	}
}

// --- unmarshal: heap vs per-message arena vs one arena per 100 -------------

func BenchmarkUnmarshalArena(b *testing.B) {
	for _, s := range codecs.Scenarios() {
		w := wire(b, s)
		b.Run(s.Name+"/Heap", func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(w)))
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				msg := s.NewPBTarget()
				if err := proto.Unmarshal(w, msg); err != nil {
					b.Fatal(err)
				}
				touch(msg)
			}
		})
		b.Run(s.Name+"/ArenaPerMessage", func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(w)))
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				a := arena.NewArena()
				msg := newArenaMsg(a, s)
				if err := proto.UnmarshalArena(a, w, msg); err != nil {
					b.Fatal(err)
				}
				touch(msg)
				a.Free()
			}
		})
		b.Run(s.Name+"/ArenaBatch100", func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(w)) * 100)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				a := arena.NewArena()
				for j := 0; j < 100; j++ {
					msg := newArenaMsg(a, s)
					if err := proto.UnmarshalArena(a, w, msg); err != nil {
						b.Fatal(err)
					}
					touch(msg)
				}
				a.Free()
			}
		})
	}
}

// --- retained batch: the pro-arena case (GC must scan the heap versions) ---

func BenchmarkUnmarshalRetained1000(b *testing.B) {
	s := func() *codecs.Scenario {
		for _, sc := range codecs.Scenarios() {
			if sc.Name == "MediumOrder" {
				return sc
			}
		}
		panic("MediumOrder")
	}()
	w := wire(b, s)
	const n = 1000
	b.Run("MediumOrder/Heap", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(w)) * n)
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			msgs := make([]proto.Message, 0, n)
			for j := 0; j < n; j++ {
				msg := s.NewPBTarget()
				if err := proto.Unmarshal(w, msg); err != nil {
					b.Fatal(err)
				}
				msgs = append(msgs, msg)
			}
			for _, m := range msgs {
				touch(m)
			}
		}
	})
	b.Run("MediumOrder/Arena", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(w)) * n)
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			a := arena.NewArena()
			msgs := make([]proto.Message, 0, n)
			for j := 0; j < n; j++ {
				msg := newArenaMsg(a, s)
				if err := proto.UnmarshalArena(a, w, msg); err != nil {
					b.Fatal(err)
				}
				msgs = append(msgs, msg)
			}
			for _, m := range msgs {
				touch(m)
			}
			a.Free()
		}
	})
}

// --- marshal: heap vs heap+UseCachedSize (the fair control) vs arena -------

func BenchmarkMarshalArena(b *testing.B) {
	for _, s := range codecs.Scenarios() {
		size := proto.Size(s.PBVal)
		b.Run(s.Name+"/Heap", func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(size))
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				out, err := proto.Marshal(s.PBVal)
				if err != nil {
					b.Fatal(err)
				}
				sink += len(out)
			}
		})
		b.Run(s.Name+"/HeapPreallocCachedSize", func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(size))
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				// Same trick as MarshalArena — Size just computed, message
				// unmutated — but with a plain heap buffer.
				out, err := proto.MarshalOptions{UseCachedSize: true}.MarshalAppend(make([]byte, 0, proto.Size(s.PBVal)), s.PBVal)
				if err != nil {
					b.Fatal(err)
				}
				sink += len(out)
			}
		})
		b.Run(s.Name+"/ArenaPerMessage", func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(size))
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				a := arena.NewArena()
				out, err := proto.MarshalArena(a, s.PBVal)
				if err != nil {
					b.Fatal(err)
				}
				sink += len(out)
				a.Free()
			}
		})
		b.Run(s.Name+"/ArenaBatch100", func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(size) * 100)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				a := arena.NewArena()
				for j := 0; j < 100; j++ {
					out, err := proto.MarshalArena(a, s.PBVal)
					if err != nil {
						b.Fatal(err)
					}
					sink += len(out)
				}
				a.Free()
			}
		})
	}
}

// --- round-trip: so arena can appear alongside the 9 main codecs ----------
// MarshalArena into the arena, UnmarshalArena back out of those bytes,
// touch, Free. Heap control is proto.Marshal + proto.Unmarshal in the
// same experiment build.

func BenchmarkRoundTripArena(b *testing.B) {
	for _, s := range codecs.Scenarios() {
		size := proto.Size(s.PBVal)
		b.Run(s.Name+"/Heap", func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(size))
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				out, err := proto.Marshal(s.PBVal)
				if err != nil {
					b.Fatal(err)
				}
				msg := s.NewPBTarget()
				if err := proto.Unmarshal(out, msg); err != nil {
					b.Fatal(err)
				}
				touch(msg)
			}
		})
		b.Run(s.Name+"/ArenaPerMessage", func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(size))
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				a := arena.NewArena()
				out, err := proto.MarshalArena(a, s.PBVal)
				if err != nil {
					b.Fatal(err)
				}
				msg := newArenaMsg(a, s)
				if err := proto.UnmarshalArena(a, out, msg); err != nil {
					b.Fatal(err)
				}
				touch(msg)
				a.Free()
			}
		})
		b.Run(s.Name+"/ArenaBatch100", func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(size) * 100)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				a := arena.NewArena()
				for j := 0; j < 100; j++ {
					out, err := proto.MarshalArena(a, s.PBVal)
					if err != nil {
						b.Fatal(err)
					}
					msg := newArenaMsg(a, s)
					if err := proto.UnmarshalArena(a, out, msg); err != nil {
						b.Fatal(err)
					}
					touch(msg)
				}
				a.Free()
			}
		})
	}
}
