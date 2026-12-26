package l2solo

import "embed"

//go:embed migrations/*.sql web/dist
var Assets embed.FS
