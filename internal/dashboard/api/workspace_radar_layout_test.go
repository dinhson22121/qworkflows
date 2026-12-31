package api

import (
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

func TestRadarCardsCarryTheirSlotAndNodeID(t *testing.T) {
	ws := richWorkspace()
	ws.Graph.Leads[0].Tool = "gemini"
	ws.Graph.Leads[0].Project = "shop"
	body := getWorkspaceWithHeaders(t, ws, "/workspace", nil, englishHeaders)

	for _, want := range []string{
		`data-radar-node="lead-1" data-radar-slot="lead|gemini|shop"`,
		`data-radar-node="agent-1" data-radar-slot="sub|lead|gemini|shop|tdd-guide"`,
		`data-radar-node="agent-3" data-radar-slot="sub|lead|gemini|shop|ui-designer"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("radar missing %s", want)
		}
	}
}

func TestRadarLinesAndSparksNameTheirEndsByNodeID(t *testing.T) {
	body := getWorkspaceWithHeaders(t, richWorkspace(), "/workspace", nil, englishHeaders)

	for _, want := range []string{
		`data-from="owner" data-to="lead-1"`,
		`data-from="lead-1" data-to="agent-1"`,
		`data-from="lead-1" data-to="agent-3"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("radar missing %s", want)
		}
	}
}

func TestRadarOwnerIsOneFocusableGroupWithAHint(t *testing.T) {
	body := getWorkspaceWithHeaders(t, richWorkspace(), "/workspace", nil, englishHeaders)

	if !strings.Contains(body, `<g class="radar-owner-node" data-radar-node="owner" data-radar-slot="owner" tabindex="0" role="img" aria-label="You">`) {
		t.Fatal("owner group is not one focusable node")
	}
	if !strings.Contains(body, `<title>Drag to move, or Alt &#43; arrow keys</title>`) {
		t.Fatal("owner has no move hint")
	}
}

func TestRadarResetButtonIsHiddenAtFirstAndLocalised(t *testing.T) {
	en := getWorkspaceWithHeaders(t, richWorkspace(), "/workspace", nil, englishHeaders)
	vi := getWorkspaceWithHeaders(t, richWorkspace(), "/workspace", nil, map[string]string{"Accept-Language": "vi"})

	if !strings.Contains(en, `class="radar-choice radar-reset" data-radar-reset hidden>Reset layout</button>`) {
		t.Fatal("english reset button missing or not hidden")
	}
	if !strings.Contains(vi, `data-radar-reset hidden>Đặt lại bố cục</button>`) {
		t.Fatal("vietnamese reset button missing")
	}
	if !strings.Contains(vi, "<title>Kéo để di chuyển, hoặc Alt &#43; phím mũi tên</title>") {
		t.Fatal("vietnamese move hint missing")
	}
}

func TestRadarMoreCardIsNamedAfterItsLead(t *testing.T) {
	ws := richWorkspace()
	ws.Graph.Leads[0].Hidden = 2
	body := getWorkspaceWithHeaders(t, ws, "/workspace", nil, englishHeaders)

	if !strings.Contains(body, `data-radar-node="lead-1-more" data-radar-slot="more|lead|`+application.SourceClaudeCode+`|"`) {
		t.Fatal("more card has no node id or slot after its lead")
	}
}

func TestRadarNodeIDAndLeadSlotDefaultToClaudeCode(t *testing.T) {
	if got := radarNodeID(domain.RadarCard{ID: "lead-1", More: 3}); got != "lead-1-more" {
		t.Fatalf("more node id = %q", got)
	}
	if got := radarNodeID(domain.RadarCard{ID: "agent-1"}); got != "agent-1" {
		t.Fatalf("agent node id = %q", got)
	}
	lead := application.GraphLead{ID: "lead-1", Project: "shop"}
	if got := radarLeadSlot(lead); got != "lead|"+application.SourceClaudeCode+"|shop" {
		t.Fatalf("lead slot = %q", got)
	}
}
