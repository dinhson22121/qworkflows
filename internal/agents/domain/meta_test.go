package domain

import "testing"

func TestParseMetaReadsSubagentFields(t *testing.T) {
	tests := []struct {
		name string
		data string
		want SubagentMeta
	}{
		{
			name: "model wins over the effort model",
			data: `{"agentType":"code-reviewer","description":"review diff","model":"claude-sonnet-4","pickedEffortModel":"claude-opus-5-5","finished":true}`,
			want: SubagentMeta{AgentType: "code-reviewer", Description: "review diff", Model: "claude-sonnet-4", Finished: true},
		},
		{
			name: "model without effort model",
			data: `{"agentType":"Explore","model":"claude-haiku-5-5","pickedEffortModel":""}`,
			want: SubagentMeta{AgentType: "Explore", Model: "claude-haiku-5-5"},
		},
		{
			name: "effort model is used when model is missing",
			data: `{"agentType":"Explore","pickedEffortModel":"claude-opus-5-5"}`,
			want: SubagentMeta{AgentType: "Explore", Model: "claude-opus-5-5"},
		},
		{
			name: "missing optional fields are zero",
			data: `{}`,
			want: SubagentMeta{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseMeta([]byte(tt.data))

			if err != nil {
				t.Fatalf("ParseMeta() error = %v", err)
			}
			if got != tt.want {
				t.Fatalf("ParseMeta() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestParseMetaRejectsInvalidJSON(t *testing.T) {
	_, err := ParseMeta([]byte(`{"agentType":`))

	if err == nil {
		t.Fatal("ParseMeta() error = nil, want error for invalid JSON")
	}
}
