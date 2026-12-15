package wiring

import (
	"database/sql"

	"github.com/Wei-Shaw/sub2api/internal/customize/modules/requesttrace"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

func ProvideRequestTrace(db *sql.DB, cipher service.SecretEncryptor, settings *service.SettingService) *requesttrace.Handler {
	store := &requesttrace.Store{DB: db, Cipher: cipher}
	return &requesttrace.Handler{Runtime: requesttrace.Start(store, settings.CustomExtensions())}
}
