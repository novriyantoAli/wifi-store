package auth

import (
	"vibe-ddd-golang/internal/application/auth/handler"
	"vibe-ddd-golang/internal/application/auth/repository"
	"vibe-ddd-golang/internal/application/auth/service"

	"go.uber.org/fx"
)

// Module provides all auth domain dependencies
var Module = fx.Options(
	fx.Provide(
		repository.NewAuthRepository,
		service.NewAuthService,
		handler.NewAuthHandler,
	),
)
