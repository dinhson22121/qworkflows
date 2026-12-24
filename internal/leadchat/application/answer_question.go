package application

import "github.com/dinhson22121/qworkflows/internal/leadchat/domain"

type AnswerQuestion struct {
	Sessions *Sessions
}

func (c AnswerQuestion) Execute(user, id, requestID string, answers []domain.QuestionAnswer) error {
	user = normaliseUser(user)
	sess, err := c.Sessions.lookupOwned(user, id)
	if err != nil {
		return err
	}
	pending, ok := sess.pendingQuestion(requestID)
	if !ok {
		return ErrUnknownRequest
	}
	if !domain.ValidateAnswers(pending.questions, answers) {
		return ErrInvalidAnswers
	}
	req, claimed := sess.claimPending(requestID)
	if !claimed {
		return ErrUnknownRequest
	}
	return c.Sessions.settlePending(sess, req, decision{
		message: domain.AnsweredMessage(req.questions, answers),
		outcome: domain.AuditAnswered,
		user:    user,
		by:      byUser,
	})
}
