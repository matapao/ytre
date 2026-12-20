package shell

// The one MCP server (gates.MCP): each door proves who its caller is, and
// the caller gets the view its grant gives. Loopback: /mcp with a turn's
// token or a local credential, and /mcp/turn/{key}, the turn's token in the
// path, for the runtimes started with it. The AI chats come in at the
// connector's name (assistants.go, authserver.go).

import (
	"net/http"
	"strings"

	"github.com/matapao/ytre/internal/gates"
)

func (s *shell) mcpRoutes(mux *http.ServeMux) {
	mux.Handle("/mcp", gates.LocalDoor(s.mcp, s.localCaller))
	mux.HandleFunc("/mcp/turn/{key}", func(w http.ResponseWriter, r *http.Request) {
		if !gates.LocalMCP(w, r) {
			return
		}
		c, ok := s.turns.caller(r.PathValue("key"))
		if !ok {
			http.NotFound(w, r)
			return
		}
		s.mcp.Serve(w, r, c)
	})
}

// localCaller is whom a bearer token at /mcp names: a running turn's
// runtime, or a local client with a credential from the mcp-tokens file.
func (s *shell) localCaller(r *http.Request) (gates.Caller, bool) {
	if token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
		if c, ok := s.turns.caller(token); ok {
			return c, true
		}
	}
	return s.srv.LocalCaller(r)
}
