package model

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
)

// Deterministic payload generators (fixed seed => reproducible wire sizes).
// Cardinalities are the "shape" knobs for each scenario; see README.

const (
	BatchSize       = 500  // EventBatch events
	TelemetryPoints = 2000 // Telemetry readings/timestamps/temperatures
	OrderItems      = 5    // MediumOrder line items
	LogFieldCount   = 20   // LogEntry map entries
)

var (
	pages     = []string{"/home", "/pricing", "/products/42", "/checkout", "/blog/protobuf-vs-json", "/search?q=golang"}
	referrers = []string{"https://google.com/search", "https://news.ycombinator.com/item?id=1", "", "https://example.com/landing"}
	words     = []string{"alpha", "bravo", "cache", "delta", "encode", "format", "golang", "http", "index", "json", "kafka", "latency", "marshal", "network", "order", "proto", "query", "rpc", "schema", "trace"}
	first     = []string{"Ada", "Grace", "Linus", "Margaret", "Alan", "Barbara", "Donald", "Radia"}
	last      = []string{"Lovelace", "Hopper", "Torvalds", "Hamilton", "Turing", "Liskov", "Knuth", "Perlman"}
	cities    = []string{"Berlin", "Munich", "Hamburg", "Cologne", "Vienna", "Zurich"}
	products  = []string{"Widget Pro", "Gadget X", "USB-C Cable 2m", "Mechanical Keyboard", "27in Monitor", "Ergonomic Chair", "Noise-Cancelling Headphones", "Laptop Stand"}
)

func pick(r *rand.Rand, xs []string) string { return xs[r.Intn(len(xs))] }

func hexID(r *rand.Rand, n int) string {
	const hex = "0123456789abcdef"
	var b strings.Builder
	for i := 0; i < n; i++ {
		b.WriteByte(hex[r.Intn(len(hex))])
	}
	return b.String()
}

func sentence(r *rand.Rand, n int) string {
	ws := make([]string, n)
	for i := range ws {
		ws[i] = pick(r, words)
	}
	return strings.Join(ws, " ")
}

func makeEvent(r *rand.Rand, i int) *SmallEvent {
	return &SmallEvent{
		ID:        uint64(1_000_000 + i),
		Type:      int32(1 + r.Intn(4)),
		TsUnixMs:  1735689600000 + int64(i)*137,
		UserID:    uint64(r.Intn(1_000_000)),
		SessionID: hexID(r, 32),
		Page:      pick(r, pages),
		Referrer:  pick(r, referrers),
		IsBot:     r.Intn(20) == 0,
		Value:     math.Round(r.Float64()*1000) / 10,
		Attrs: map[string]string{
			"campaign": pick(r, words),
			"device":   pick(r, []string{"mobile", "desktop", "tablet"}),
			"region":   pick(r, []string{"eu-west", "us-east", "ap-south"}),
		},
	}
}

// NewSmallEvent — scenario 1.
func NewSmallEvent() *SmallEvent { return makeEvent(rand.New(rand.NewSource(1)), 7) }

// NewMediumOrder — scenario 2.
func NewMediumOrder() *MediumOrder {
	r := rand.New(rand.NewSource(2))
	items := make([]*LineItem, OrderItems)
	var total int64
	for i := range items {
		price := int64(499 + r.Intn(20000))
		qty := int32(1 + r.Intn(3))
		items[i] = &LineItem{
			SKU:            fmt.Sprintf("SKU-%05d", r.Intn(99999)),
			Name:           pick(r, products),
			Quantity:       qty,
			UnitPriceCents: price,
			DiscountPct:    math.Round(r.Float64()*20) / 2,
		}
		total += price * int64(qty)
	}
	name := pick(r, first) + " " + pick(r, last)
	return &MediumOrder{
		OrderID:       "ord_" + hexID(r, 24),
		Status:        int32(1 + r.Intn(4)),
		CreatedUnixMs: 1735689600000,
		Customer: &Customer{
			ID:    uint64(r.Intn(1_000_000)),
			Name:  name,
			Email: strings.ToLower(strings.ReplaceAll(name, " ", ".")) + "@example.com",
			Address: &Address{
				Street:  fmt.Sprintf("%d %s Street", 1+r.Intn(200), pick(r, words)),
				City:    pick(r, cities),
				Zip:     fmt.Sprintf("%05d", r.Intn(99999)),
				Country: "DE",
			},
			LoyaltyTier: int32(r.Intn(4)),
		},
		Items:      items,
		TotalCents: total,
		Currency:   "EUR",
		Metadata: map[string]string{
			"source": "web", "channel": "organic", "coupon": "WELCOME10",
			"warehouse": "eu-1", "priority": "normal", "gift": "false",
		},
		Tags: []string{"web", "eu", "promo", "returning-customer"},
	}
}

// NewEventBatch — scenario 3.
func NewEventBatch() *EventBatch {
	r := rand.New(rand.NewSource(3))
	events := make([]*SmallEvent, BatchSize)
	for i := range events {
		events[i] = makeEvent(r, i)
	}
	return &EventBatch{Events: events}
}

// NewTelemetry — scenario 4. Readings are rounded to 3 decimals (typical
// sensor precision); full float64 repr would inflate JSON further.
func NewTelemetry() *Telemetry {
	r := rand.New(rand.NewSource(4))
	t := &Telemetry{
		DeviceID:     "sensor-" + hexID(r, 12),
		TsUnixMs:     1735689600000,
		SampleRateHz: 100,
		Readings:     make([]float64, TelemetryPoints),
		TimestampsMs: make([]int64, TelemetryPoints),
		Temperatures: make([]float32, TelemetryPoints),
	}
	for i := 0; i < TelemetryPoints; i++ {
		t.Readings[i] = math.Round((20+10*math.Sin(float64(i)/50)+r.Float64())*1000) / 1000
		t.TimestampsMs[i] = 1735689600000 + int64(i)*10
		t.Temperatures[i] = float32(math.Round((18+r.Float64()*8)*10) / 10)
	}
	return t
}

// NewLogEntry — scenario 5.
func NewLogEntry() *LogEntry {
	r := rand.New(rand.NewSource(5))
	fields := make(map[string]string, LogFieldCount)
	for i := 0; i < LogFieldCount; i++ {
		fields[fmt.Sprintf("field_%02d_%s", i, pick(r, words))] = sentence(r, 3)
	}
	var stack strings.Builder
	for i := 0; i < 8; i++ {
		fmt.Fprintf(&stack, "goroutine 1 [running]:\nmain.%s(%s)\n\t/app/internal/%s/handler.go:%d +0x%x\n",
			pick(r, words), hexID(r, 8), pick(r, words), 10+r.Intn(400), r.Intn(0xfff))
	}
	return &LogEntry{
		TsUnixMs: 1735689600123,
		Level:    "error",
		Service:  "checkout-api",
		Message:  "failed to process order: " + sentence(r, 25) + " (retry \"3\" exhausted)",
		TraceID:  hexID(r, 32),
		Stack:    stack.String(),
		Fields:   fields,
		Tags:     []string{"prod", "eu-west-1", "v1.42.0", "canary"},
	}
}
