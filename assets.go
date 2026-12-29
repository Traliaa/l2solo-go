package l2solo

import "embed"

//go:embed migrations/*.sql web/dist web/portal
var Assets embed.FS
