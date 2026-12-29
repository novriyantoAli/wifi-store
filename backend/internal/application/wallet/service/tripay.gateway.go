package service

import (
	"vibe-ddd-golang/internal/config"
	"vibe-ddd-golang/internal/pkg/tripay"
)

// NewTripayClient binds the configured merchant credentials to the gateway client
// the wallet service depends on, so the composition root stays free of Tripay
// transport details.
func NewTripayClient(cfg *config.Config) tripay.Client {
	if cfg == nil {
		return tripay.NewClient(tripay.Config{})
	}
	return tripay.NewClient(tripay.Config{
		APIKey:       cfg.Marketplace.TripayAPIKey,
		PrivateKey:   cfg.Marketplace.TripayPrivateKey,
		MerchantCode: cfg.Marketplace.TripayMerchantCode,
		BaseURL:      cfg.Marketplace.TripayBaseURL,
		CallbackURL:  cfg.Marketplace.TripayCallbackURL,
	})
}
