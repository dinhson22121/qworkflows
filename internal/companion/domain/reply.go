package domain

import (
	"strings"
	"time"
	"unicode/utf8"
)

const (
	MaxReplyRunes = 280
	MaxNotesRunes = 4000
	MaxDraftRunes = 2000
)

type Draft struct {
	LeadID string
	Text   string
}

type Reply struct {
	Text     string
	Gesture  Gesture
	Mood     Mood
	Draft    *Draft
	Fallback bool
	Meter    Meter
}

type Notes struct {
	Text      string
	UpdatedAt time.Time
}

func NewReply(text string, gesture Gesture, mood Mood, draft *Draft) Reply {
	if !gesture.Valid() {
		gesture = GestureIdle
	}
	if !mood.Valid() {
		mood = MoodIdle
	}
	var cleanDraft *Draft
	if draft != nil {
		trimmed := TruncateRunes(strings.TrimSpace(draft.Text), MaxDraftRunes)
		if trimmed != "" {
			cleanDraft = &Draft{
				LeadID: strings.TrimSpace(draft.LeadID),
				Text:   trimmed,
			}
		}
	}
	return Reply{
		Text:    TruncateRunes(withoutLeadID(text, cleanDraft), MaxReplyRunes),
		Gesture: gesture,
		Mood:    mood,
		Draft:   cleanDraft,
	}
}

func withoutLeadID(text string, draft *Draft) string {
	if draft == nil || draft.LeadID == "" || !strings.Contains(text, draft.LeadID) {
		return strings.TrimSpace(text)
	}
	return strings.Join(strings.Fields(strings.ReplaceAll(text, draft.LeadID, "")), " ")
}

func NewNotes(text string, updatedAt time.Time) Notes {
	return Notes{
		Text:      TruncateRunes(strings.TrimSpace(text), MaxNotesRunes),
		UpdatedAt: updatedAt,
	}
}

func TruncateRunes(text string, limit int) string {
	if limit <= 0 || utf8.RuneCountInString(text) <= limit {
		if limit <= 0 {
			return ""
		}
		return text
	}
	runes := []rune(text)
	return string(runes[:limit])
}
