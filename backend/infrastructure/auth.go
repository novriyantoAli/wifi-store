package infrastructure

import (
	"vibe-ddd-golang/internal/config"
	"vibe-ddd-golang/internal/pkg/jwt"
	"vibe-ddd-golang/internal/pkg/sms"

	"go.uber.org/zap"
)

// NewJWTManager builds the shared access-token signer/verifier from auth config.
func NewJWTManager(cfg *config.Config) *jwt.Manager {
	return jwt.NewManager(cfg.Auth.JWTSecret, cfg.Auth.JWTIssuer, cfg.Auth.AccessTTL)
}

// NewSMSSender selects the SMS delivery implementation. "log" (the default)
// writes messages to the application log; additional providers implement
// sms.Sender and are registered here.
func NewSMSSender(cfg *config.Config, logger *zap.Logger) sms.Sender {
	switch cfg.Auth.SMSProvider {
	default:
		return sms.NewLogSender(logger)
	}
}
