// Package migrations holds the SQL migration files. They are built into the binary.
// Add new files only. Never change a file that has already run.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
