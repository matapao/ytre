package shell

// The one MCP server (gates.MCP): each endpoint proves who its caller is, and
// the caller gets the view its grant gives. Loopback: /mcp with a turn's
// token, which its driver sends as a bearer token, or a local credential. The
// AI chats come in at the connector's name (assistants.go, authserver.go).

import (
	"net/http"
	"strings"

	"github.com/matapao/ytre/internal/gates"
)

func (s *shell) mcpRoutes(mux *http.ServeMux) {
	mux.Handle("/mcp", gates.LocalEndpoint(s.mcp, s.localCaller))
}

// localCaller is whom a bearer token at /mcp names: a running turn's
// driver, or a local client with a credential from the mcp-tokens file.
func (s *shell) localCaller(r *http.Request) (gates.Caller, bool) {
	if token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
		if c, ok := s.turns.caller(token); ok {
			return c, true
		}
	}
	return s.srv.LocalCaller(r)
}
