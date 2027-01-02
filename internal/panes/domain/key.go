package domain

type Key string

const (
	KeyEscape Key = "escape"
	KeyEnter  Key = "enter"
	KeyUp     Key = "up"
	KeyDown   Key = "down"
	KeyYes    Key = "y"
	KeyNo     Key = "n"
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
	string(KeyYes):    KeyYes,
	string(KeyNo):     KeyNo,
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

func (k Key) IsLiteral() bool {
	return isChoiceKey(k) || k == KeyYes || k == KeyNo
}

func isChoiceKey(k Key) bool {
	return len(k) == 1 && string(k) >= firstChoiceKey && string(k) <= lastChoiceKey
}
