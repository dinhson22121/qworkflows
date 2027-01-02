package domain

type Key string

const (
	KeyEscape Key = "escape"
	KeyEnter  Key = "enter"
	KeyUp     Key = "up"
	KeyDown   Key = "down"
	KeyTab    Key = "tab"
)

const (
	firstChoiceKey = "1"
	lastChoiceKey  = "9"
)

var namedKeys = map[string]Key{
	string(KeyEscape): KeyEscape,
	string(KeyEnter):  KeyEnter,
	string(KeyUp):     KeyUp,
	string(KeyDown):   KeyDown,
	string(KeyTab):    KeyTab,
}

func ParseKey(raw string) (Key, bool) {
	if key, ok := namedKeys[raw]; ok {
		return key, true
	}
	if isChoiceKey(Key(raw)) {
		return Key(raw), true
	}
	return "", false
}

func (k Key) NeedsQuestion() bool {
	return k != KeyEscape
}

func (k Key) IsChoice() bool {
	return isChoiceKey(k)
}

func isChoiceKey(k Key) bool {
	return len(k) == 1 && string(k) >= firstChoiceKey && string(k) <= lastChoiceKey
}
