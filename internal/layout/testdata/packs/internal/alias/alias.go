package alias

import (
	reg "example.com/m/internal/registry"
	core "example.com/m/schema"
)

var _, _ = reg.Parse(core.FS)
