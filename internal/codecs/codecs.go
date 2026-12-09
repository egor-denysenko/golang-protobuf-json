// Package codecs is the shared registry of scenarios x codecs used by the
// benchmarks (bench/), the correctness tests and cmd/report, so every
// number in the repo comes from one definition of "the same workload".
package codecs

import (
	stdjson "encoding/json"
	jsonv2 "encoding/json/v2"
	"fmt"

	sonic "github.com/bytedance/sonic"
	fxcbor "github.com/fxamacker/cbor/v2"
	goccy "github.com/goccy/go-json"
	"github.com/mailru/easyjson"
	segjson "github.com/segmentio/encoding/json"
	ugcodec "github.com/ugorji/go/codec"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	pb "github.com/egor-denysenko/golang-protobuf-json/gen/pb"
	"github.com/egor-denysenko/golang-protobuf-json/internal/easymodel"
	"github.com/egor-denysenko/golang-protobuf-json/internal/model"
)

// VTMessage is implemented by every vtprotobuf-generated message.
type VTMessage interface {
	proto.Message
	MarshalVT() ([]byte, error)
	MarshalToSizedBufferVT([]byte) (int, error)
	UnmarshalVT([]byte) error
	SizeVT() int
}

type Scenario struct {
	Name string
	Desc string

	JSONVal       any // populated *model.X
	NewJSONTarget func() any
	PBVal         proto.Message // populated *pb.X (same logical data)
	NewPBTarget   func() proto.Message
	EasyVal       any // populated *easymodel.X
	NewEasyTarget func() any
}

func Scenarios() []*Scenario {
	ev, ord, batch, tel, log := model.NewSmallEvent(), model.NewMediumOrder(), model.NewEventBatch(), model.NewTelemetry(), model.NewLogEntry()
	sc := []*Scenario{
		{Name: "SmallEvent", Desc: "single analytics/API event, 10 fields, 3-entry map",
			JSONVal: ev, NewJSONTarget: func() any { return &model.SmallEvent{} },
			PBVal: ev.ToPB(), NewPBTarget: func() proto.Message { return &pb.SmallEvent{} },
			NewEasyTarget: func() any { return &easymodel.SmallEvent{} }},
		{Name: "MediumOrder", Desc: "nested e-commerce order, 5 line items, maps+tags",
			JSONVal: ord, NewJSONTarget: func() any { return &model.MediumOrder{} },
			PBVal: ord.ToPB(), NewPBTarget: func() proto.Message { return &pb.MediumOrder{} },
			NewEasyTarget: func() any { return &easymodel.MediumOrder{} }},
		{Name: "LargeBatch", Desc: "500 x SmallEvent (list API / bulk import)",
			JSONVal: batch, NewJSONTarget: func() any { return &model.EventBatch{} },
			PBVal: batch.ToPB(), NewPBTarget: func() proto.Message { return &pb.EventBatch{} },
			NewEasyTarget: func() any { return &easymodel.EventBatch{} }},
		{Name: "Telemetry", Desc: "2000 float64 + 2000 int64 + 2000 float32 (IoT time series)",
			JSONVal: tel, NewJSONTarget: func() any { return &model.Telemetry{} },
			PBVal: tel.ToPB(), NewPBTarget: func() proto.Message { return &pb.Telemetry{} },
			NewEasyTarget: func() any { return &easymodel.Telemetry{} }},
		{Name: "LogEntry", Desc: "structured log: long strings, stack trace, 20-entry map",
			JSONVal: log, NewJSONTarget: func() any { return &model.LogEntry{} },
			PBVal: log.ToPB(), NewPBTarget: func() proto.Message { return &pb.LogEntry{} },
			NewEasyTarget: func() any { return &easymodel.LogEntry{} }},
	}
	for _, s := range sc {
		s.EasyVal = toEasy(s)
	}
	return sc
}

// toEasy builds the easymodel twin via one stdlib JSON round-trip (setup only).
func toEasy(s *Scenario) any {
	raw, err := stdjson.Marshal(s.JSONVal)
	if err != nil {
		panic(err)
	}
	out := s.NewEasyTarget()
	if err := stdjson.Unmarshal(raw, out); err != nil {
		panic(err)
	}
	return out
}

// Codec is one library under test. Unmarshal returns the decoded value so
// callers can sink it (anti-DCE) and verify equality.
type Codec struct {
	Name      string
	Format    string // "json" | "cbor" | "protobuf" | "protojson"
	Marshal   func(s *Scenario) ([]byte, error)
	Unmarshal func(s *Scenario, data []byte) (any, error)
}

// ugorjiCBOR caches per-type encode/decode plans; safe for concurrent use.
// Zero value = definite-length encoding, unsorted maps (library defaults).
var ugorjiCBOR ugcodec.CborHandle

func jsonCodec(name string,
	marshal func(any) ([]byte, error),
	unmarshal func([]byte, any) error) Codec {
	return Codec{Name: name, Format: "json",
		Marshal: func(s *Scenario) ([]byte, error) { return marshal(s.JSONVal) },
		Unmarshal: func(s *Scenario, data []byte) (any, error) {
			out := s.NewJSONTarget()
			return out, unmarshal(data, out)
		}}
}

func Codecs() []Codec {
	return []Codec{
		jsonCodec("stdjson", stdjson.Marshal, stdjson.Unmarshal),
		jsonCodec("jsonv2", func(v any) ([]byte, error) { return jsonv2.Marshal(v) },
			func(b []byte, v any) error { return jsonv2.Unmarshal(b, v) }),
		jsonCodec("goccy", goccy.Marshal, goccy.Unmarshal),
		jsonCodec("sonic", sonic.Marshal, sonic.Unmarshal),
		jsonCodec("segmentio", segjson.Marshal, segjson.Unmarshal),
		{Name: "easyjson", Format: "json",
			Marshal: func(s *Scenario) ([]byte, error) {
				m, ok := s.EasyVal.(easyjson.Marshaler)
				if !ok {
					return nil, fmt.Errorf("%T is not easyjson.Marshaler", s.EasyVal)
				}
				return easyjson.Marshal(m)
			},
			Unmarshal: func(s *Scenario, data []byte) (any, error) {
				out := s.NewEasyTarget()
				u, ok := out.(easyjson.Unmarshaler)
				if !ok {
					return nil, fmt.Errorf("%T is not easyjson.Unmarshaler", out)
				}
				return out, easyjson.Unmarshal(data, u)
			}},
		// CBOR: self-describing binary, same Go data model as JSON (no
		// codegen, no schema). Both libraries read the model's `json` tags
		// for field names, so keys match the JSON codecs byte-for-byte.
		// Library defaults throughout (unsorted maps, no float narrowing).
		{Name: "fxamacker", Format: "cbor",
			Marshal: func(s *Scenario) ([]byte, error) { return fxcbor.Marshal(s.JSONVal) },
			Unmarshal: func(s *Scenario, data []byte) (any, error) {
				out := s.NewJSONTarget()
				return out, fxcbor.Unmarshal(data, out)
			}},
		{Name: "ugorji", Format: "cbor",
			Marshal: func(s *Scenario) ([]byte, error) {
				var buf []byte
				err := ugcodec.NewEncoderBytes(&buf, &ugorjiCBOR).Encode(s.JSONVal)
				return buf, err
			},
			Unmarshal: func(s *Scenario, data []byte) (any, error) {
				out := s.NewJSONTarget()
				return out, ugcodec.NewDecoderBytes(data, &ugorjiCBOR).Decode(out)
			}},
		{Name: "protobuf", Format: "protobuf",
			Marshal: func(s *Scenario) ([]byte, error) { return proto.Marshal(s.PBVal) },
			Unmarshal: func(s *Scenario, data []byte) (any, error) {
				out := s.NewPBTarget()
				return out, proto.Unmarshal(data, out)
			}},
		{Name: "vtprotobuf", Format: "protobuf",
			Marshal: func(s *Scenario) ([]byte, error) { return s.PBVal.(VTMessage).MarshalVT() },
			Unmarshal: func(s *Scenario, data []byte) (any, error) {
				out := s.NewPBTarget().(VTMessage)
				return out, out.UnmarshalVT(data)
			}},
		{Name: "protojson", Format: "protojson",
			Marshal: func(s *Scenario) ([]byte, error) { return protojson.Marshal(s.PBVal) },
			Unmarshal: func(s *Scenario, data []byte) (any, error) {
				out := s.NewPBTarget()
				return out, protojson.Unmarshal(data, out)
			}},
	}
}
