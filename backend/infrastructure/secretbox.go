package infrastructure

import (
	"vibe-ddd-golang/internal/config"
	"vibe-ddd-golang/internal/pkg/secretbox"
)

// NewSecretBox builds the AES-256-GCM box that keeps provisioning credentials
// reversible on retry, keyed by marketplace.credential_key. Config validation
// refuses the development default in production.
func NewSecretBox(cfg *config.Config) (*secretbox.Box, error) {
	return secretbox.New(cfg.Marketplace.CredentialKey)
}
