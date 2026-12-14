// Package migrations holds the SQL files that build the database.
// They are embedded INTO the compiled program, so the .exe carries them along.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS