// Package worlddb configures the game world's PostgreSQL connections.
package worlddb

import (
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Writer rejects read-only replicas on each new multi-node connection.
// A single endpoint may also have TLS fallbacks. Leave those, and explicit
// target_session_attrs policies, unchanged.
func Writer(base *pgx.ConnConfig) *pgx.ConnConfig {
	cfg := base.Copy()
	for _, other := range cfg.Fallbacks {
		if cfg.ValidateConnect == nil && (other.Host != cfg.Host || other.Port != cfg.Port) {
			cfg.ValidateConnect = pgconn.ValidateConnectTargetSessionAttrsReadWrite
			break
		}
	}
	return cfg
}
