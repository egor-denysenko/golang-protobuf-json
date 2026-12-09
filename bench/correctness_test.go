package bench_test

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/andybalholm/brotli"
	"github.com/klauspost/compress/s2"
	"github.com/klauspost/compress/zstd"
	"github.com/pierrec/lz4/v4"
	"google.golang.org/protobuf/proto"

	"github.com/egor-denysenko/golang-protobuf-json/internal/codecs"
)

// TestRoundTrip: decoded value must equal the original for every codec.
// JSON + CBOR codecs: reflect.DeepEqual against the model/easymodel value.
// Protobuf + protojson: proto.Equal against the pb value.
func TestRoundTrip(t *testing.T) {
	for _, s := range codecs.Scenarios() {
		for _, c := range codecs.Codecs() {
			t.Run(s.Name+"/"+c.Name, func(t *testing.T) {
				data, err := c.Marshal(s)
				if err != nil {
					t.Fatalf("marshal: %v", err)
				}
				if len(data) == 0 {
					t.Fatal("empty encoding")
				}
				dec, err := c.Unmarshal(s, data)
				if err != nil {
					t.Fatalf("unmarshal: %v", err)
				}
				switch c.Format {
				case "protobuf", "protojson":
					if !proto.Equal(dec.(proto.Message), s.PBVal) {
						t.Fatalf("proto round-trip mismatch\n got: %v\nwant: %v", dec, s.PBVal)
					}
				default:
					want := s.JSONVal
					if c.Name == "easyjson" {
						want = s.EasyVal
					}
					if !reflect.DeepEqual(dec, want) {
						t.Fatalf("JSON round-trip mismatch\n got: %#v\nwant: %#v", dec, want)
					}
				}
			})
		}
	}
}

// TestProtobufInterop: official and vtprotobuf must read each other's bytes.
func TestProtobufInterop(t *testing.T) {
	for _, s := range codecs.Scenarios() {
		vtBytes, err := s.PBVal.(codecs.VTMessage).MarshalVT()
		if err != nil {
			t.Fatal(err)
		}
		intoOfficial := s.NewPBTarget()
		if err := proto.Unmarshal(vtBytes, intoOfficial); err != nil {
			t.Fatalf("%s: official cannot read vtprotobuf: %v", s.Name, err)
		}
		if !proto.Equal(intoOfficial, s.PBVal) {
			t.Fatalf("%s: vt->official mismatch", s.Name)
		}
		officialBytes, err := proto.Marshal(s.PBVal)
		if err != nil {
			t.Fatal(err)
		}
		intoVT := s.NewPBTarget().(codecs.VTMessage)
		if err := intoVT.UnmarshalVT(officialBytes); err != nil {
			t.Fatalf("%s: vtprotobuf cannot read official: %v", s.Name, err)
		}
		if !proto.Equal(intoVT, s.PBVal) {
			t.Fatalf("%s: official->vt mismatch", s.Name)
		}
	}
}

func gzipLen(t *testing.T, data []byte) int {
	t.Helper()
	var buf bytes.Buffer
	w, _ := gzip.NewWriterLevel(&buf, gzip.DefaultCompression)
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Len()
}

// TestWireSizes prints (go test -v) the raw + gzip wire sizes per format.
func TestWireSizes(t *testing.T) {
	byName := map[string]codecs.Codec{}
	for _, c := range codecs.Codecs() {
		switch c.Name {
		case "stdjson", "protobuf", "protojson", "fxamacker", "ugorji":
			byName[c.Name] = c
		}
	}
	for _, s := range codecs.Scenarios() {
		j, _ := byName["stdjson"].Marshal(s)
		p, _ := byName["protobuf"].Marshal(s)
		pj, _ := byName["protojson"].Marshal(s)
		cb, _ := byName["fxamacker"].Marshal(s)
		ug, _ := byName["ugorji"].Marshal(s)
		t.Logf("%-12s json=%7d B (gzip %7d)  protobuf=%7d B (gzip %7d)  cbor=%7d B (gzip %7d)  cbor-ugorji=%7d B  protojson=%7d B  proto/json=%.0f%%",
			s.Name, len(j), gzipLen(t, j), len(p), gzipLen(t, p), len(cb), gzipLen(t, cb), len(ug), len(pj), 100*float64(len(p))/float64(len(j)))
	}
}

// TestWireSizesCompressed compares JSON / CBOR / Protobuf wire sizes under
// modern compressors (zstd at 3 levels, s2, lz4, brotli-11) against the gzip
// baseline. Sizes are exact; compression times are one-shot with reused
// encoders on a possibly busy machine — indicative only, not benchmark cells.
// ugorji is omitted: its wire sizes are identical to fxamacker's.
func TestWireSizesCompressed(t *testing.T) {
	pick := map[string]codecs.Codec{}
	for _, c := range codecs.Codecs() {
		switch c.Name {
		case "stdjson", "fxamacker", "protobuf":
			pick[c.Name] = c
		}
	}

	zw := func(level zstd.EncoderLevel) *zstd.Encoder {
		w, err := zstd.NewWriter(nil, zstd.WithEncoderLevel(level))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = w.Close() })
		return w
	}
	zFast, zDef, zBest := zw(zstd.SpeedFastest), zw(zstd.SpeedDefault), zw(zstd.SpeedBestCompression)

	var gzBuf bytes.Buffer
	gzW, _ := gzip.NewWriterLevel(&gzBuf, gzip.DefaultCompression)
	var lz lz4.Compressor

	algos := []struct {
		name string
		fn   func([]byte) ([]byte, error)
	}{
		{"gzip", func(b []byte) ([]byte, error) {
			gzBuf.Reset()
			gzW.Reset(&gzBuf)
			if _, err := gzW.Write(b); err != nil {
				return nil, err
			}
			if err := gzW.Close(); err != nil {
				return nil, err
			}
			return gzBuf.Bytes(), nil
		}},
		{"zstd-fast", func(b []byte) ([]byte, error) { return zFast.EncodeAll(b, nil), nil }},
		{"zstd", func(b []byte) ([]byte, error) { return zDef.EncodeAll(b, nil), nil }},
		{"zstd-best", func(b []byte) ([]byte, error) { return zBest.EncodeAll(b, nil), nil }},
		{"s2", func(b []byte) ([]byte, error) { return s2.Encode(nil, b), nil }},
		{"lz4", func(b []byte) ([]byte, error) {
			dst := make([]byte, lz4.CompressBlockBound(len(b)))
			n, err := lz.CompressBlock(b, dst)
			if err != nil {
				return nil, err
			}
			if n == 0 {
				return b, nil // incompressible: stored raw
			}
			return dst[:n], nil
		}},
		{"brotli-11", func(b []byte) ([]byte, error) {
			var buf bytes.Buffer
			w := brotli.NewWriterLevel(&buf, brotli.BestCompression)
			if _, err := w.Write(b); err != nil {
				return nil, err
			}
			if err := w.Close(); err != nil {
				return nil, err
			}
			return buf.Bytes(), nil
		}},
	}

	for _, s := range codecs.Scenarios() {
		for _, name := range []string{"stdjson", "fxamacker", "protobuf"} {
			data, err := pick[name].Marshal(s)
			if err != nil {
				t.Fatal(err)
			}
			parts := make([]string, 0, len(algos))
			for _, a := range algos {
				start := time.Now()
				out, err := a.fn(data)
				if err != nil {
					t.Fatalf("%s/%s %s: %v", s.Name, name, a.name, err)
				}
				parts = append(parts, fmt.Sprintf("%s=%7d (%6.0fµs)", a.name, len(out), float64(time.Since(start).Microseconds())))
			}
			t.Logf("%-12s %-10s raw=%7d  %s", s.Name, name, len(data), strings.Join(parts, "  "))
		}
	}
}
