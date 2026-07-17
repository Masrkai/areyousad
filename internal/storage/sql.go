package storage

import _ "embed"

// Embedded SQL statements. Using embed keeps the binary self-contained
// (no runtime filesystem reads), preserving the single-binary deploy target.

//go:embed sql/schema.sql
var schemaSQL string

//go:embed sql/insert_state_change.sql
var insertStateChangeSQL string

//go:embed sql/insert_probe_result.sql
var insertProbeResultSQL string
