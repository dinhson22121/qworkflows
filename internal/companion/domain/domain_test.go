package domain

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestMoodAndGestureParsing(t *testing.T) {
	for _, raw := range []string{"idle", "HAPPY", " worried ", "focused", "sleepy"} {
		m, ok := ParseMood(raw)
		if !ok || !m.Valid() {
			t.Errorf("ParseMood(%q) = %q, %v", raw, m, ok)
		}
	}
	if _, ok := ParseMood("angry"); ok {
		t.Error("expected angry mood to be rejected")
	}
	for _, raw := range []string{"idle", "nod", "wave", "think", "type", "happy", "worried", "stretch", "sleep"} {
		g, ok := ParseGesture(raw)
		if !ok || !g.Valid() {
			t.Errorf("ParseGesture(%q) = %q, %v", raw, g, ok)
		}
	}
	if _, ok := ParseGesture("jump"); ok {
		t.Error("expected jump gesture to be rejected")
	}
}

func TestReplyAndNotesLimits(t *testing.T) {
	longText := strings.Repeat("à", MaxReplyRunes+50)
	longDraft := strings.Repeat("x", MaxDraftRunes+20)
	reply := NewReply(longText, Gesture("bad"), Mood("bad"), &Draft{LeadID: " lead-1 ", Text: longDraft})

	if utf8.RuneCountInString(reply.Text) != MaxReplyRunes {
		t.Fatalf("reply runes = %d, want %d", utf8.RuneCountInString(reply.Text), MaxReplyRunes)
	}
	if reply.Gesture != GestureIdle || reply.Mood != MoodIdle {
		t.Fatalf("invalid gesture/mood not normalized: %+v", reply)
	}
	if reply.Draft == nil || reply.Draft.LeadID != "lead-1" || utf8.RuneCountInString(reply.Draft.Text) != MaxDraftRunes {
		t.Fatalf("draft = %+v", reply.Draft)
	}
	emptyDraftReply := NewReply("hi", GestureWave, MoodHappy, &Draft{LeadID: "l1", Text: "   "})
	if emptyDraftReply.Draft != nil {
		t.Fatalf("blank draft should be nil: %+v", emptyDraftReply.Draft)
	}
	now := time.Date(2026, 12, 25, 1, 0, 0, 0, time.UTC)
	notes := NewNotes(strings.Repeat("n", MaxNotesRunes+100), now)
	if utf8.RuneCountInString(notes.Text) != MaxNotesRunes || !notes.UpdatedAt.Equal(now) {
		t.Fatalf("notes len = %d", utf8.RuneCountInString(notes.Text))
	}
	if got := TruncateRunes("abc", 0); got != "" {
		t.Fatalf("TruncateRunes(0) = %q", got)
	}
}

func TestMeterAndBudgetRollover(t *testing.T) {
	var meter Meter
	meter.Add(Usage{ContextTokens: 1000, InputTokens: 400, OutputTokens: 100, CachedTokens: 200, CostUSD: 0.01, Elapsed: 50 * time.Millisecond})
	meter.Add(Usage{ContextTokens: 1500, InputTokens: 500, OutputTokens: 200, CachedTokens: 300, CostUSD: 0.02, Elapsed: 70 * time.Millisecond})

	if meter.Steps != 2 || meter.TotalTokens() != 1700 || meter.ContextTokens != 1500 {
		t.Fatalf("meter = %+v", meter)
	}
	if !strings.Contains(meter.Summary(), "steps=2") || !strings.Contains(meter.Summary(), "in=900") {
		t.Fatalf("summary = %q", meter.Summary())
	}

	budget := NewBudget(0)
	if budget.DailyTokens != DefaultDailyTokens {
		t.Fatalf("default budget = %d", budget.DailyTokens)
	}
	small := NewBudget(1000)
	var ledger DayLedger
	day1 := time.Date(2026, 12, 25, 10, 0, 0, 0, time.Local)
	day2 := day1.Add(24 * time.Hour)

	ledger.Consume(600, day1)
	if ledger.Used(day1) != 600 || ledger.Remaining(small, day1) != 400 || ledger.Exhausted(small, day1) {
		t.Fatalf("day1 ledger state unexpected: used=%d rem=%d", ledger.Used(day1), ledger.Remaining(small, day1))
	}
	ledger.Consume(500, day1)
	if !ledger.Exhausted(small, day1) || ledger.Remaining(small, day1) != 0 {
		t.Fatalf("expected budget exhausted")
	}
	if ledger.Used(day2) != 0 || ledger.Remaining(small, day2) != 1000 {
		t.Fatalf("expected budget reset on next local day")
	}
}

func TestNewReplyLeavesTheDraftLeadIDOutOfTheText(t *testing.T) {
	draft := &Draft{LeadID: "lead-0042", Text: "run the tests"}
	got := NewReply("Draft for lead lead-0042 (idle) is ready.", GestureNod, MoodHappy, draft)
	if want := "Draft for lead (idle) is ready."; got.Text != want {
		t.Fatalf("text = %q, want %q", got.Text, want)
	}
	if got.Draft == nil || got.Draft.LeadID != "lead-0042" {
		t.Fatalf("draft lost its lead: %+v", got.Draft)
	}
	if plain := NewReply("  two  spaces\nkept ", GestureNod, MoodHappy, draft); plain.Text != "two  spaces\nkept" {
		t.Fatalf("text without the id changed: %q", plain.Text)
	}
}
