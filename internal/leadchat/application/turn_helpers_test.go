package application

import "testing"

func sendTurn(t *testing.T, h *harness, id string) {
	t.Helper()
	if err := (SendMessage{Sessions: h.sessions}).Execute(testUser, id, "run it"); err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
}

func (h *harness) heldText(id string) string {
	h.t.Helper()
	sess, err := h.sessions.lookup(id)
	if err != nil {
		h.t.Fatalf("lookup: %v", err)
	}
	sess.mu.Lock()
	defer sess.mu.Unlock()
	return sess.held
}
