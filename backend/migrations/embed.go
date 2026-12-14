package migrations

import "embed"

// FS embeds all sequential SQL migrations for the macwell_seo database.
//
//go:embed *.sql
var FS embed.FS
