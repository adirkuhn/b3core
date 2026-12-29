package main

import (
	"testing"
	"time"
)

// at is 12:00 in São Paulo on Monday 2026-12-28.
var at = time.Date(2026, 12, 28, 15, 0, 0, 0, time.UTC)

// The values Profit gave in the probe of 2026-12-28, as RTD types them.
func probed(b *Book, now time.Time) {
	for field, v := range map[string]any{"DAT": "28/12/2026", "HOR": "10:13:45", "ULT": 7.75, "ABE": 7.57, "MAX": 7.75, "MIN": 7.57,
		"FEC": 7.4, "OCP": 7.66, "OVD": 7.71, "NEG": int32(2), "VOL": 15500.0} {
		b.Apply("PETRA359", field, v, now)
	}
	for field, v := range map[string]any{"DAT": "28/12/2026", "HOR": "11:27:23", "ULT": 14.46, "OCP": 14.450000000000001, "OVD": 14.46,
		"NEG": int32(5063), "VOL": 1.37914636e+08} {
		b.Apply("BBAS3", field, v, now)
	}
	// An option nobody offers, and empty values of a share.
	for field, v := range map[string]any{"DAT": "23/12/2026", "HOR": "16:11:15", "ULT": 11.81, "OCP": 0.0, "OVD": 0.0, "NEG": int32(7), "VOL": "-"} {
		b.Apply("PETRA31", field, v, now)
	}
}

func TestTheBookReadsTheFieldsOfProfit(t *testing.T) {
	b := NewBook()
	probed(b, at)
	got := map[string]Quote{}
	for _, p := range b.Pending(at, 10) {
		got[p.Quote.Ticker] = p.Quote
	}
	if len(got) != 3 {
		t.Fatalf("pending = %+v", got)
	}
	q := got["PETRA359"]
	if *q.Last != 7.75 || *q.Bid != 7.66 || *q.Ask != 7.71 || *q.Open != 7.57 || *q.High != 7.75 || *q.Low != 7.57 || *q.PreviousClose != 7.4 ||
		*q.Trades != 2 || *q.Volume != 15500 || !q.QuotedAt.Equal(at) {
		t.Errorf("option = %+v", q)
	}
	// HOR is the time of B3, three hours behind UTC.
	if want := time.Date(2026, 12, 28, 13, 13, 45, 0, time.UTC); q.TradedAt == nil || !q.TradedAt.Equal(want) {
		t.Errorf("traded at %v, want %v", q.TradedAt, want)
	}
	if share := got["BBAS3"]; *share.Bid != 14.45 || share.Open != nil || *share.Volume != 137914636 {
		t.Errorf("share = %+v", share)
	}
	if none := got["PETRA31"]; none.Bid != nil || none.Ask != nil || none.Volume != nil || *none.Last != 11.81 {
		t.Errorf("no offer = %+v", none)
	}
}

func TestTheBookSendsWhatChangedAndRefreshesTheRest(t *testing.T) {
	b := NewBook()
	probed(b, at)
	first := b.Pending(at, 2)
	if len(first) != 2 || first[0].Quote.Ticker != "BBAS3" || first[1].Quote.Ticker != "PETRA31" {
		t.Fatalf("a bounded push = %+v", first)
	}
	b.Ack(first)
	if rest := b.Pending(at, 10); len(rest) != 1 || rest[0].Quote.Ticker != "PETRA359" {
		t.Fatalf("after the ack = %+v", rest)
	}
	b.Ack(b.Pending(at, 10))
	if none := b.Pending(at.Add(time.Minute), 10); len(none) != 0 {
		t.Errorf("nothing changed = %+v", none)
	}
	// A change arriving while a push is on its way is sent again.
	later := at.Add(time.Minute)
	b.Apply("PETRA359", "OCP", 7.68, later)
	sent := b.Pending(later, 10)
	b.Apply("PETRA359", "OCP", 7.69, later)
	b.Ack(sent)
	if again := b.Pending(later, 10); len(again) != 1 || *again[0].Quote.Bid != 7.69 {
		t.Errorf("a change during the push = %+v", again)
	}
	// The same value is no change.
	b.Ack(b.Pending(later, 10))
	b.Apply("PETRA359", "OCP", 7.69, later)
	if none := b.Pending(later, 10); len(none) != 0 {
		t.Errorf("the same value = %+v", none)
	}
	// Every ticker is sent again after five minutes, so b3core keeps it fresh.
	if all := b.Pending(at.Add(6*time.Minute), 10); len(all) != 3 {
		t.Errorf("the refresh = %+v", all)
	}
}

func TestTheBookForgetsTickersNoLongerFollowed(t *testing.T) {
	b := NewBook()
	probed(b, at)
	b.Keep([]string{"PETRA359"})
	if got := b.Pending(at, 10); len(got) != 1 || got[0].Quote.Ticker != "PETRA359" {
		t.Errorf("pending = %+v", got)
	}
}

func TestATickerWithoutAnyPriceIsNotSent(t *testing.T) {
	b := NewBook()
	b.Apply("PETRB99", "ULT", 0.0, at)
	b.Apply("PETRB99", "OCP", 0.0, at)
	if got := b.Pending(at, 10); len(got) != 0 {
		t.Errorf("pending = %+v", got)
	}
}

func TestATradeTimeOutOfReachIsNotSent(t *testing.T) {
	b := NewBook()
	// Profit tells an option that never traded with the zero date of OLE.
	for field, v := range map[string]any{"DAT": "30/12/1899", "HOR": "00:00:00", "OCP": 0.01} {
		b.Apply("PETRA1W1", field, v, at)
	}
	for field, v := range map[string]any{"DAT": "30/12/2026", "HOR": "10:00:00", "OCP": 0.02} {
		b.Apply("PETRA2W1", field, v, at)
	}
	for _, p := range b.Pending(at, 10) {
		if p.Quote.TradedAt != nil {
			t.Errorf("%s traded at %v", p.Quote.Ticker, p.Quote.TradedAt)
		}
	}
}
