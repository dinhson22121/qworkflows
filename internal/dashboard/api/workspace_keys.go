package api

const (
	wsKeyTitle            = "ws.title"
	wsKeyHeadTokens       = "ws.head.tokens"
	wsKeyHeadTokensNote   = "ws.head.tokens.note"
	wsKeyHeadActive       = "ws.head.active"
	wsKeyHeadLimit        = "ws.head.limit"
	wsKeyKPIRunningNote   = "ws.kpi.running.note"
	wsKeyLimit5           = "ws.kpi.limit5"
	wsKeyLimit7           = "ws.kpi.limit7"
	wsKeyGraphRoot        = "ws.graph.root"
	wsKeyGraphDelegating  = "ws.graph.delegating"
	wsKeyGraphHiddenLeads = "ws.graph.hidden_leads"
	wsKeyGraphHiddenSubs  = "ws.graph.hidden_subagents"
	wsKeyFeedStarted      = "ws.feed.started"
	wsKeyFeedFinished     = "ws.feed.finished"
	wsKeyChatTitle        = "ws.chat.title"
	wsKeyCompanionName    = "ws.companion.name"
	wsKeyCompanionState   = "ws.companion.state."
	wsKeyCompanionLines   = "ws.companion.lines."
	wsKeyCompanionOpen    = "ws.companion.open"
	wsKeyCompanionAsk     = "ws.companion.approval"
	wsKeyCompanionWatch   = "ws.companion.watch."
	wsKeyAgentTokens      = "ws.agent.tokens"
)

const (
	wsKeyFilterTone     = "ws.filter.tone."
	wsKeyFilterAll      = "ws.filter.all"
	wsKeyFilterStatus   = "ws.filter.status"
	wsKeyFilterFamily   = "ws.filter.family"
	wsKeyFilterClear    = "ws.filter.clear"
	wsKeyFilterButton   = "ws.filter.button"
	wsKeyShortcutMac    = "ws.shortcut.mac"
	wsKeyShortcut       = "ws.shortcut.other"
	wsKeyTerminal       = "ws.terminal.button"
	wsKeyCompanionTitle = "ws.companion.title"
)

var filterFamilies = []string{"opus", "sonnet", "haiku", "fable", "mythos", "gemini", "other"}
