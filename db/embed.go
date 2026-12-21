// Package db holds the SQL sources; the generated Go code is in internal/db.
package db

import "embed"

// Migrations contains the goose migration files.
//
//go:embed migrations/*.sql
var Migrations embed.FS
