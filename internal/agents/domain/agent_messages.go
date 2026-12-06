package domain

func (a *Agent) applyBlocks(entry Entry) []Message {
	var changed []Message
	for _, block := range entry.Blocks {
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
		return a.appendMessage(Message{
			Role:      RoleTool,
			Text:      block.Text,
			ToolName:  block.ToolName,
			ToolUseID: block.ToolUseID,
			Time:      entry.Timestamp,
		}), true
	case BlockToolResult:
		return a.attachResult(block)
	default:
		return Message{}, false
	}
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
