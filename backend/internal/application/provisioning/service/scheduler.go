package service

import (
	"context"
	"time"

	"vibe-ddd-golang/internal/config"

	"go.uber.org/fx"
	"go.uber.org/zap"
)

// Scheduler drives the retry schedule. It owns no rule: every tick asks the
// service what is due, and the service decides whether an attempt is retried,
// exhausted, or already settled (AC-ORDER-011, AC-ORDER-012). The interval is
// the configured one, so the pull path never waits longer than requirements D16
// allows.
type Scheduler struct {
	service  ProvisioningService
	interval time.Duration
	logger   *zap.Logger
	cancel   context.CancelFunc
	done     chan struct{}
}

// RegisterScheduler starts and stops the retry loop with the process. It is the
// only background work this feature adds.
func RegisterScheduler(
	lc fx.Lifecycle, service ProvisioningService, cfg *config.Config, logger *zap.Logger,
) {
	scheduler := &Scheduler{
		service:  service,
		interval: cfg.Marketplace.ProvisioningRetryInterval,
		logger:   logger,
		done:     make(chan struct{}),
	}

	lc.Append(fx.Hook{
		OnStart: func(context.Context) error {
			ctx, cancel := context.WithCancel(context.Background())
			scheduler.cancel = cancel
			go scheduler.run(ctx)
			return nil
		},
		OnStop: func(context.Context) error {
			if scheduler.cancel != nil {
				scheduler.cancel()
				<-scheduler.done
			}
			return nil
		},
	})
}

func (s *Scheduler) run(ctx context.Context) {
	defer close(s.done)
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()

	// One sweep at start recovers retries a restart would otherwise postpone.
	s.sweep(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.sweep(ctx)
		}
	}
}

func (s *Scheduler) sweep(ctx context.Context) {
	if err := s.service.RetryDue(ctx, time.Now().UTC()); err != nil {
		s.logger.Warn("Provisioning retry sweep failed", zap.Error(err))
	}
}
