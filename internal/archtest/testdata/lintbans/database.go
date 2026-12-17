package lintbans

// Imports database/sql, which depguard's pgx-only rule denies (ADR-0002 §1).
import _ "database/sql"
