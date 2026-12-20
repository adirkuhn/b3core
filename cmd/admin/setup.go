package main

import (
	"log/slog"

	"gorm.io/gorm"

	"github.com/adirkuhn/b3core/infrastructure/crypto"
	"github.com/adirkuhn/b3core/infrastructure/postgres"
)

// setupGuard logs a one-time token while the platform has no admin. Afterwards
// no token is valid.
func setupGuard(db *gorm.DB, log *slog.Logger) (crypto.OneTimeToken, error) {
	done, err := postgres.PlatformAdminExists(db)
	if err != nil || done {
		return crypto.OneTimeToken{}, err
	}
	guard, token := crypto.NewOneTimeToken()
	log.Warn("the platform is not set up, send this token to POST /api/v1/setup", "setup_token", token)
	return guard, nil
}
