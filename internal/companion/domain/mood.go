package domain

import "strings"

type Mood string

const (
	MoodIdle    Mood = "idle"
	MoodHappy   Mood = "happy"
	MoodWorried Mood = "worried"
	MoodFocused Mood = "focused"
	MoodSleepy  Mood = "sleepy"
)

type Gesture string

const (
	GestureIdle    Gesture = "idle"
	GestureNod     Gesture = "nod"
	GestureWave    Gesture = "wave"
	GestureThink   Gesture = "think"
	GestureType    Gesture = "type"
	GestureHappy   Gesture = "happy"
	GestureWorried Gesture = "worried"
	GestureStretch Gesture = "stretch"
	GestureSleep   Gesture = "sleep"
)

var validMoods = map[Mood]bool{
	MoodIdle:    true,
	MoodHappy:   true,
	MoodWorried: true,
	MoodFocused: true,
	MoodSleepy:  true,
}

var validGestures = map[Gesture]bool{
	GestureIdle:    true,
	GestureNod:     true,
	GestureWave:    true,
	GestureThink:   true,
	GestureType:    true,
	GestureHappy:   true,
	GestureWorried: true,
	GestureStretch: true,
	GestureSleep:   true,
}

func ParseMood(raw string) (Mood, bool) {
	m := Mood(strings.ToLower(strings.TrimSpace(raw)))
	return m, validMoods[m]
}

func ParseGesture(raw string) (Gesture, bool) {
	g := Gesture(strings.ToLower(strings.TrimSpace(raw)))
	return g, validGestures[g]
}

func (m Mood) Valid() bool {
	return validMoods[m]
}

func (g Gesture) Valid() bool {
	return validGestures[g]
}
