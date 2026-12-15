// Package all registers every built-in plugin. Only novadesk's main imports
// it: core never imports a plugin, and a plugin never imports another.
package all

import (
	_ "github.com/root462/NovaDesk/plugins/budget"
	_ "github.com/root462/NovaDesk/plugins/gateway"
	_ "github.com/root462/NovaDesk/plugins/groups"
	_ "github.com/root462/NovaDesk/plugins/library"
	_ "github.com/root462/NovaDesk/plugins/middleware"
	_ "github.com/root462/NovaDesk/plugins/otel"
	_ "github.com/root462/NovaDesk/plugins/redact"
	_ "github.com/root462/NovaDesk/plugins/rotation"
	_ "github.com/root462/NovaDesk/plugins/routing"
	_ "github.com/root462/NovaDesk/plugins/search"
	_ "github.com/root462/NovaDesk/plugins/sessions"
	_ "github.com/root462/NovaDesk/plugins/tools"
	_ "github.com/root462/NovaDesk/plugins/usage"
	_ "github.com/root462/NovaDesk/plugins/warmups"
)
