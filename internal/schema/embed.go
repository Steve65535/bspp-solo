package schema

import _ "embed"

//go:embed migrations.sql
var MigrationSQL string
