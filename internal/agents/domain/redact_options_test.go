package domain

import "testing"

var optionSecretCases = []redactCase{
	{name: "double dash password option with space value", input: "run --password hunter2 now", want: "run --password " + RedactedMarker + " now"},
	{name: "double dash token option with space value", input: "--token abc123", want: "--token " + RedactedMarker},
	{name: "double dash api key option with space value", input: "--api-key abc123 --x", want: "--api-key " + RedactedMarker + " --x"},
	{name: "quoted option value is redacted as a whole", input: `--client-secret "x y" --z`, want: `--client-secret "` + RedactedMarker + `" --z`},
	{name: "key file path stays readable", input: "--key-file ./id.pem", want: "--key-file ./id.pem"},
	{name: "single quoted curl header keeps the rest of the line", input: "curl -H 'X-Api-Key: abc123' https://x", want: "curl -H 'X-Api-Key: " + RedactedMarker + "' https://x"},
	{name: "mysql dash p value is redacted", input: "mysql -u root -pcorgi42 db", want: "mysql -u root -p" + RedactedMarker + " db"},
	{name: "mysqldump dash p value is redacted", input: "mysqldump -pcorgi42 app", want: "mysqldump -p" + RedactedMarker + " app"},
	{name: "mysqladmin dash p value is redacted", input: "mysqladmin -psecretvalue ping", want: "mysqladmin -p" + RedactedMarker + " ping"},
	{name: "numeric option value of a strong key is hidden", input: "--password 12345", want: "--password " + RedactedMarker},
	{name: "token option number is hidden", input: "--token 1200", want: "--token " + RedactedMarker},
}

var optionOrdinaryCases = []redactCase{
	{name: "tokens option without value at end is untouched", input: "run --tokens"},
	{name: "negated password option followed by flag is untouched", input: "--no-password --verbose", want: "--no-password --verbose"},
	{name: "option value starting with dash is untouched", input: "--password -x"},
	{name: "mysql dash p without value is untouched", input: "mysql -u root -p"},
	{name: "dash p on other commands is untouched", input: "git -pfoo status"},
	{name: "mysql in prose without dash p is untouched", input: "mysql is running on port 3306"},
}

var weakNumberCases = []redactCase{
	{name: "tokens key with number is visible", input: "tokens: 1200", want: "tokens: 1200"},
	{name: "max tokens setting with number is visible", input: "max_tokens=4096", want: "max_tokens=4096"},
	{name: "quoted tokens input with number is visible", input: `"tokens_input": 574`, want: `"tokens_input": 574`},
	{name: "tokens number with separators is visible", input: "tokens: 1,200,000", want: "tokens: 1,200,000"},
	{name: "pass counters stay visible before the next key", input: "pass: 12, fail: 0", want: "pass: 12, fail: 0"},
	{name: "auth switch is visible", input: "auth: enabled", want: "auth: enabled"},
	{name: "tokens switch is visible", input: "tokens: none", want: "tokens: none"},
	{name: "pass switch is visible", input: "pass=off", want: "pass=off"},
	{name: "long number under tokens stays readable", input: "tokens: 1234567890", want: "tokens: 1234567890"},
	{name: "singular token number is hidden", input: "token: 1200", want: "token: " + RedactedMarker},
	{name: "password schema word none stays readable", input: "password: none", want: "password: none"},
	{name: "password number is hidden", input: "password: 12345", want: "password: " + RedactedMarker},
	{name: "auth word value is hidden when secret-like", input: "auth=Xk9fQ2mZr7Lp4Wd8", want: "auth=" + RedactedMarker},
}

var prosePinnedCases = []redactCase{
	{name: "prose after password option takes the next word", input: "use --password to set it", want: "use --password " + RedactedMarker + " set it"},
}

func TestRedactHidesCommandOptionsAndMysqlPassword(t *testing.T) {
	for _, tt := range optionSecretCases {
		t.Run(tt.name, func(t *testing.T) {
			if got := Redact(tt.input); got != tt.want {
				t.Fatalf("Redact(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestRedactKeepsOrdinaryOptionsUnchanged(t *testing.T) {
	for _, tt := range optionOrdinaryCases {
		t.Run(tt.name, func(t *testing.T) {
			want := tt.input
			if tt.want != "" {
				want = tt.want
			}
			if got := Redact(tt.input); got != want {
				t.Fatalf("Redact(%q) = %q, want %q", tt.input, got, want)
			}
		})
	}
}

func TestRedactShowsPlainNumbersAndSwitchesOnlyForWeakKeys(t *testing.T) {
	for _, tt := range weakNumberCases {
		t.Run(tt.name, func(t *testing.T) {
			if got := Redact(tt.input); got != tt.want {
				t.Fatalf("Redact(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestRedactPinsProseAfterOptionName(t *testing.T) {
	for _, tt := range prosePinnedCases {
		t.Run(tt.name, func(t *testing.T) {
			if got := Redact(tt.input); got != tt.want {
				t.Fatalf("Redact(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}
