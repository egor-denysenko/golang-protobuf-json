package model

import pb "github.com/egor-denysenko/golang-protobuf-json/gen/pb"

func (e *SmallEvent) ToPB() *pb.SmallEvent {
	return &pb.SmallEvent{
		Id: e.ID, Type: pb.EventType(e.Type), TsUnixMs: e.TsUnixMs,
		UserId: e.UserID, SessionId: e.SessionID, Page: e.Page,
		Referrer: e.Referrer, IsBot: e.IsBot, Value: e.Value, Attrs: e.Attrs,
	}
}

func (o *MediumOrder) ToPB() *pb.MediumOrder {
	items := make([]*pb.LineItem, len(o.Items))
	for i, it := range o.Items {
		items[i] = &pb.LineItem{Sku: it.SKU, Name: it.Name, Quantity: it.Quantity,
			UnitPriceCents: it.UnitPriceCents, DiscountPct: it.DiscountPct}
	}
	var cust *pb.Customer
	if o.Customer != nil {
		cust = &pb.Customer{Id: o.Customer.ID, Name: o.Customer.Name, Email: o.Customer.Email,
			LoyaltyTier: o.Customer.LoyaltyTier}
		if a := o.Customer.Address; a != nil {
			cust.Address = &pb.Address{Street: a.Street, City: a.City, Zip: a.Zip, Country: a.Country}
		}
	}
	return &pb.MediumOrder{
		OrderId: o.OrderID, Status: pb.OrderStatus(o.Status), CreatedUnixMs: o.CreatedUnixMs,
		Customer: cust, Items: items, TotalCents: o.TotalCents, Currency: o.Currency,
		Metadata: o.Metadata, Tags: o.Tags,
	}
}

func (b *EventBatch) ToPB() *pb.EventBatch {
	events := make([]*pb.SmallEvent, len(b.Events))
	for i, e := range b.Events {
		events[i] = e.ToPB()
	}
	return &pb.EventBatch{Events: events}
}

func (t *Telemetry) ToPB() *pb.Telemetry {
	return &pb.Telemetry{
		DeviceId: t.DeviceID, TsUnixMs: t.TsUnixMs, SampleRateHz: t.SampleRateHz,
		Readings: t.Readings, TimestampsMs: t.TimestampsMs, Temperatures: t.Temperatures,
	}
}

func (l *LogEntry) ToPB() *pb.LogEntry {
	return &pb.LogEntry{
		TsUnixMs: l.TsUnixMs, Level: l.Level, Service: l.Service, Message: l.Message,
		TraceId: l.TraceID, Stack: l.Stack, Fields: l.Fields, Tags: l.Tags,
	}
}
