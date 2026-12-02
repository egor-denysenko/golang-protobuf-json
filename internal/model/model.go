// Package model defines the plain-Go structs used by every JSON library.
// They mirror proto/bench.proto field-for-field so JSON and Protobuf carry
// exactly the same logical payload. Two deliberate pro-JSON choices keep the
// comparison conservative (see README "Fairness notes"):
//   - enums are numeric (int32), not the string names many JSON APIs use;
//   - timestamps are int64 epoch-ms, not RFC3339 strings.
package model

type SmallEvent struct {
	ID        uint64            `json:"id"`
	Type      int32             `json:"type"`
	TsUnixMs  int64             `json:"ts_unix_ms"`
	UserID    uint64            `json:"user_id"`
	SessionID string            `json:"session_id"`
	Page      string            `json:"page"`
	Referrer  string            `json:"referrer"`
	IsBot     bool              `json:"is_bot"`
	Value     float64           `json:"value"`
	Attrs     map[string]string `json:"attrs"`
}

type Address struct {
	Street  string `json:"street"`
	City    string `json:"city"`
	Zip     string `json:"zip"`
	Country string `json:"country"`
}

type Customer struct {
	ID          uint64   `json:"id"`
	Name        string   `json:"name"`
	Email       string   `json:"email"`
	Address     *Address `json:"address"`
	LoyaltyTier int32    `json:"loyalty_tier"`
}

type LineItem struct {
	SKU            string  `json:"sku"`
	Name           string  `json:"name"`
	Quantity       int32   `json:"quantity"`
	UnitPriceCents int64   `json:"unit_price_cents"`
	DiscountPct    float64 `json:"discount_pct"`
}

type MediumOrder struct {
	OrderID       string            `json:"order_id"`
	Status        int32             `json:"status"`
	CreatedUnixMs int64             `json:"created_unix_ms"`
	Customer      *Customer         `json:"customer"`
	Items         []*LineItem       `json:"items"`
	TotalCents    int64             `json:"total_cents"`
	Currency      string            `json:"currency"`
	Metadata      map[string]string `json:"metadata"`
	Tags          []string          `json:"tags"`
}

type EventBatch struct {
	Events []*SmallEvent `json:"events"`
}

type Telemetry struct {
	DeviceID     string    `json:"device_id"`
	TsUnixMs     int64     `json:"ts_unix_ms"`
	SampleRateHz int32     `json:"sample_rate_hz"`
	Readings     []float64 `json:"readings"`
	TimestampsMs []int64   `json:"timestamps_ms"`
	Temperatures []float32 `json:"temperatures"`
}

type LogEntry struct {
	TsUnixMs int64             `json:"ts_unix_ms"`
	Level    string            `json:"level"`
	Service  string            `json:"service"`
	Message  string            `json:"message"`
	TraceID  string            `json:"trace_id"`
	Stack    string            `json:"stack"`
	Fields   map[string]string `json:"fields"`
	Tags     []string          `json:"tags"`
}
