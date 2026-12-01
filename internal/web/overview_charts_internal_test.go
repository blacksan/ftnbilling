package web

import (
	"testing"
	"time"

	"ispbill/internal/billing"
	"ispbill/internal/store"
)

// The Money charts count revenue as the tiles do, by EAT day and calendar month, and new houses by week.
func TestBuildMoney(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, billing.EAT) // a Wednesday
	at := func(y int, m time.Month, d, h int) time.Time { return time.Date(y, m, d, h, 0, 0, 0, billing.EAT) }
	pays := []store.Payment{
		{Method: "mpesa-stk", Status: store.PayApplied, AmountKES: 1500, PackageID: "p10", PaidAt: at(2026, 12, 2, 8)},
		{Method: "mpesa-c2b", Status: store.PayApplied, AmountKES: 2500, PackageID: "p20", PaidAt: at(2026, 12, 1, 23)},
		{Method: "mpesa-c2b", Status: store.PayApplied, AmountKES: 500, PackageID: "p10", PaidAt: at(2026, 11, 3, 0)},  // day 30 back: in
		{Method: "mpesa-c2b", Status: store.PayApplied, AmountKES: 700, PackageID: "p10", PaidAt: at(2026, 11, 2, 23)}, // 31 days: months only
		{Method: "mpesa-c2b", Status: store.PayApplied, AmountKES: 900, PaidAt: at(2026, 1, 15, 12)},                   // 12 months back: in
		{Method: "mpesa-c2b", Status: store.PayApplied, AmountKES: 999, PaidAt: at(2025, 12, 31, 12)},                  // 13 months: out
		{Method: "voucher", Status: store.PayApplied, AmountKES: 5000, PaidAt: at(2026, 12, 2, 9)},                     // not revenue
		{Method: "mpesa-c2b", Status: store.PayUnmatched, AmountKES: 300, PaidAt: at(2026, 12, 2, 9)},                  // not revenue
	}
	accts := []store.Account{{CreatedAt: at(2026, 12, 1, 9)}, {CreatedAt: at(2026, 11, 30, 9)}, {CreatedAt: at(2026, 11, 29, 9)}, {CreatedAt: at(2026, 9, 1, 9)}, {}}
	m := buildMoney(pays, accts, now)
	if m.Days[29] != 1500 || m.Days[28] != 2500 || m.Days[0] != 500 {
		t.Errorf("days: today %d, yesterday %d, first %d", m.Days[29], m.Days[28], m.Days[0])
	}
	sum := 0
	for _, v := range m.Days {
		sum += v
	}
	if sum != 4500 {
		t.Errorf("30-day revenue %d, want 4500", sum)
	}
	if m.Months[11] != 4000 || m.Months[10] != 1200 || m.Months[0] != 900 {
		t.Errorf("months: %v", m.Months)
	}
	if m.ByPlan["p10"] != [2]int{2000, 2} || m.ByPlan["p20"] != [2]int{2500, 1} || len(m.ByMethod) != 2 || m.ByMethod["mpesa-c2b"] != [2]int{3000, 2} {
		t.Errorf("mix: plan %v method %v", m.ByPlan, m.ByMethod)
	}
	// weeks start on Monday EAT: 30 Nov to 2 Dec is this week, 29 Nov the week before
	if m.Weeks[11] != 2 || m.Weeks[10] != 1 || !m.AnyNew {
		t.Errorf("weeks: %v", m.Weeks)
	}
	if m.WeekStart.Weekday() != time.Monday {
		t.Errorf("weeks start on %v", m.WeekStart.Weekday())
	}
	if e := buildMoney(nil, nil, now); e.AnyRevenue || e.AnyNew || len(e.ByPlan) != 0 {
		t.Error("no data, no charts")
	}
}
