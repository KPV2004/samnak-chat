// Package migrations embeds the project module's goose migrations. The files
// sit under "project/" because migrations.Run reads the "<owner>" directory of
// the FS it is given.
package migrations

import "embed"

//go:embed project/*.sql
var FS embed.FS
