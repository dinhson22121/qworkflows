package domain

import (
	"crypto/sha256"
	"strings"
)

const blockKeySeparator = "\x00"

func (a *Agent) applyBlocks(entry Entry) []Message {
	var changed []Message
	for _, block := range entry.Blocks {
		if a.alreadySeen(entry, block) {
			continue
		}
		if msg, ok := a.applyBlock(entry, block); ok {
			changed = append(changed, msg)
		}
	}
	return changed
}

func (a *Agent) applyBlock(entry Entry, block Block) (Message, bool) {
	switch block.Kind {
	case BlockText:
		if block.Text == "" {
			return Message{}, false
		}
		return a.appendMessage(Message{Role: entry.Role, Text: block.Text, Time: entry.Timestamp}), true
	case BlockToolUse:
		a.startTool(entry, block)
		return a.appendMessage(Message{
			Role:      RoleTool,
			Text:      block.Text,
			ToolName:  block.ToolName,
			ToolUseID: block.ToolUseID,
			Time:      entry.Timestamp,
		}), true
	case BlockToolResult:
		a.finishTool(block.ToolUseID)
		a.observeOutcome(entry, block)
		return a.attachResult(block)
	default:
		return Message{}, false
	}
}

func (a *Agent) alreadySeen(entry Entry, block Block) bool {
	if entry.Role != RoleAssistant || entry.MessageID == "" || block.Kind == BlockToolResult {
		return false
	}
	key := blockKey(entry.MessageID, block)
	if a.seenBlocks == nil {
		a.seenBlocks = map[[sha256.Size]byte]struct{}{}
	}
	if _, seen := a.seenBlocks[key]; seen {
		return true
	}
	a.seenBlocks[key] = struct{}{}
	return false
}

func blockKey(messageID string, block Block) [sha256.Size]byte {
	identity := block.Text
	if block.Kind == BlockToolUse {
		identity = block.ToolUseID
	}
	return sha256.Sum256([]byte(strings.Join([]string{messageID, string(block.Kind), identity}, blockKeySeparator)))
}

func (a *Agent) appendMessage(msg Message) Message {
	a.nextSeq++
	msg.Seq = a.nextSeq
	a.Messages = append(a.Messages, msg)
	if excess := len(a.Messages) - MaxMessages; excess > 0 {
		a.Messages = append([]Message(nil), a.Messages[excess:]...)
	}
	return msg
}

func (a *Agent) attachResult(block Block) (Message, bool) {
	if block.ToolUseID == "" {
		return Message{}, false
	}
	for index := len(a.Messages) - 1; index >= 0; index-- {
		msg := &a.Messages[index]
		if msg.Role == RoleTool && msg.ToolUseID == block.ToolUseID {
			msg.Result = block.Text
			msg.HasResult = true
			msg.IsError = block.IsError
			return *msg, true
		}
	}
	return Message{}, false
}
