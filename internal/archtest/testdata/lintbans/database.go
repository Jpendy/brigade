package lintbans

// Imports database/sql and pgx's adapter for it, which depguard's pgx-only rule denies (ADR-0002 §1).
import (
	_ "database/sql"

	_ "github.com/jackc/pgx/v5/stdlib"
)
