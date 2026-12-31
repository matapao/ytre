package shell

import (
	"context"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/matapao/ytre/internal/gates"
	"github.com/matapao/ytre/internal/graph"
)

// callConnection is a call an app's page makes itself of a tool of its app's
// own connection, with no agent runtime. It goes through the gates as a
// turn's does, and ends when the page no longer waits for it.
func (s *shell) callConnection(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	}
	if !readObject(w, r, 1<<20, &body) || !s.mayWrite(w, r, 0) {
		return
	}
	app, n := r.PathValue("app"), s.g.Node(body.Name)
	_, client := s.g.Owner(n)
	if n == nil || !n.IsCall() || client != app+"."+r.PathValue("id") || callerOf(r) != app {
		writeJSON(w, 404, map[string]any{"error": "no such tool"})
		return
	}
	if body.Arguments == nil {
		body.Arguments = map[string]any{}
	}
	generation := s.appHost(app)
	origin := &graph.Origin{App: app, Installation: metaOf(s.data, app).Installation, CanSend: func() bool {
		return s.appHost(app) == generation && s.activeApp(app) && s.deviceCurrent(r, app)
	}}
	if d, _ := r.Context().Value(deviceKey{}).(*Device); d != nil {
		origin.Device = d.ID
	}
	req := &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{Name: n.Name}}
	res, h, _ := s.srv.Dispatch(req, n, body.Arguments, origin, "") //nolint:contextcheck // awaitCall ends a held call with the request
	if h != nil {
		if res = s.awaitCall(r.Context(), h); res == nil {
			return
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, gates.WithoutBytes(res))
}

// awaitCall is what h is answered, nil once nobody waits for it: then it is
// cancelled, and nothing that waited is sent.
func (s *shell) awaitCall(ctx context.Context, h *gates.Held) *mcp.CallToolResult {
	select {
	case <-h.Ended():
	case <-ctx.Done():
		s.srv.CancelHeld(h.ID, h.Owner)
		return nil
	}
	now, ok := s.srv.Held(h.ID)
	if !ok || now.Final == nil {
		return errorResult("This held call is no longer available.")
	}
	return now.Final
}
