// Package sms delivers one-time codes and other transactional messages.
//
// The Sender seam keeps the auth domain independent of a specific provider: the
// log sender ships today, a real provider implements the same interface later.
package sms

import (
	"context"

	"go.uber.org/zap"
)

// Sender delivers a single text message to an E.164 phone number.
type Sender interface {
	Send(ctx context.Context, to, message string) error
}

// LogSender writes messages to the application log instead of sending them. It is
// the development default and must not be used where delivery is required.
type LogSender struct {
	logger *zap.Logger
}

func NewLogSender(logger *zap.Logger) *LogSender {
	return &LogSender{logger: logger}
}

func (s *LogSender) Send(ctx context.Context, to, message string) error {
	s.logger.Info("sms dispatched via log provider",
		zap.String("to", to),
		zap.String("message", message),
	)
	return nil
}
