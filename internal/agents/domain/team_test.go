package domain

import "testing"

func TestTeamResolverResolveUsesFirstMatchingRule(t *testing.T) {
	resolver := NewTeamResolver([]TeamRule{
		{Pattern: "code-reviewer", Team: TeamQgate},
		{Pattern: "*build-resolver", Team: "dev"},
		{Pattern: "*", Team: "catch-all"},
	})
	tests := []struct {
		name      string
		agentType string
		want      string
	}{
		{name: "exact match", agentType: "code-reviewer", want: TeamQgate},
		{name: "glob suffix match", agentType: "java-build-resolver", want: "dev"},
		{name: "first rule wins over later wildcard", agentType: "code-reviewer", want: TeamQgate},
		{name: "wildcard catches everything else", agentType: "Plan", want: "catch-all"},
		{name: "empty agent type falls back to other", agentType: "", want: TeamOther},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := resolver.Resolve(tt.agentType); got != tt.want {
				t.Fatalf("Resolve(%q) = %q, want %q", tt.agentType, got, tt.want)
			}
		})
	}
}

func TestTeamResolverResolveFallsBackToOtherWithoutMatch(t *testing.T) {
	tests := []struct {
		name  string
		rules []TeamRule
	}{
		{name: "no rules", rules: nil},
		{name: "rules do not match", rules: []TeamRule{{Pattern: "tdd-guide", Team: TeamQgate}}},
		{name: "malformed pattern never matches", rules: []TeamRule{{Pattern: "[", Team: TeamQgate}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resolver := NewTeamResolver(tt.rules)
			if got := resolver.Resolve("Explore"); got != TeamOther {
				t.Fatalf("Resolve() = %q, want %q", got, TeamOther)
			}
		})
	}
}

func TestNewTeamResolverCopiesRules(t *testing.T) {
	rules := []TeamRule{{Pattern: "planner", Team: "ba"}}
	resolver := NewTeamResolver(rules)
	rules[0].Team = "mutated"

	got := resolver.Resolve("planner")

	if got != "ba" {
		t.Fatalf("Resolve() = %q, want %q after caller mutated its slice", got, "ba")
	}
}
