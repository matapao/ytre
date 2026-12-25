package shell

// What an AI chat changes waits for the person. It is asked from outside, so it
// waits in the inbox, as what a service answers does, and is made once they let
// it in: that change alone, or from then on each of its kind by that chat to
// that app. It is tried first, so that they are asked about nothing that can't
// be made or changes nothing, and has every check again as it is made. The chat
// gets the result, or after a while that it still waits.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/matapao/ytre/internal/gates"
	"github.com/matapao/ytre/internal/graph"
	"github.com/matapao/ytre/internal/identity"
	"github.com/matapao/ytre/internal/textutil"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	maxChatChanges = 8   // of one chat, waiting
	maxListedFiles = 100 // on a card, which a page reads every few seconds
)

var (
	errAsks = errors.New("the change waits for the person")
	errSame = errors.New("nothing changed")
)

// chatEdit is a change an AI chat asks for: tried until the person has let it
// in, and then made. A nil one is no chat's.
type chatEdit struct {
	id       string // the chat's
	accepted bool
	files    []fileChange // tried: the files it would change
}

// asks says whether it is only tried.
func (c *chatEdit) asks() bool { return c != nil && !c.accepted }

// tried ends a change that is only tried, once it is ready in the folder to:
// with errSame when it leaves the app in from ("" for a new one) as it is,
// otherwise with errAsks.
func (c *chatEdit) tried(from, to string) error {
	if !c.asks() {
		return nil
	}
	var err error
	if c.files, err = compareFolders(from, to); err != nil {
		return err
	}
	if len(c.files) == 0 {
		return errSame
	}
	return errAsks
}

// chatChange is a chat's change that waits.
type chatChange struct {
	chat, digest string
	what         string // it does, for the chat
	size         int    // of all the chat sent
	asked        time.Time
	held         *gates.Held
	run          func(*chatEdit) *mcp.CallToolResult // tries or makes it: nil where it waits for the person
}

// chatChanges are the changes that wait, by the held call each is.
type chatChanges struct {
	mu       sync.Mutex
	waiting  map[string]*chatChange
	patience time.Duration // how long a chat's request waits with its change
}

// askChange makes the change that the chat id asks for with tool, once the
// person lets it in. change tries or makes it, and is nil where it asks.
func (s *shell) askChange(ctx context.Context, id, tool string, args map[string]any, change func(*chatEdit) *mcp.CallToolResult) *mcp.CallToolResult {
	run := func(chat *chatEdit) *mcp.CallToolResult {
		return s.remote.within(id, str(args, "app"), tool == "deploy_app", func() *mcp.CallToolResult { return change(chat) })
	}
	tried := &chatEdit{id: id}
	if res := run(tried); res != nil {
		return res
	}
	h, err := s.holdChange(id, tool, args, tried.files, run)
	if err != nil {
		return errorResult("%s", s.withoutPath(err))
	}
	if h.ID == "" {
		return h.Final
	}
	patience := time.NewTimer(s.chatChanges.patience)
	defer patience.Stop()
	select {
	case <-h.Ended():
		if end, ok := s.srv.Held(h.ID); ok {
			res := *end.Final
			return &res
		}
		return errorResult("The change waited too long for the person, and wasn't made.")
	case <-ctx.Done():
	case <-patience.C:
	}
	return textResult(identity.Say("Not made yet: it waits for the person, who approves or declines it in {product}. Once they approve it is made, also after this answer. " +
		"list_apps says whether it still waits, and app_history which versions were made. Sent again while it waits, it is the same change."))
}

// holdChange holds the change until the person decides, or finds that it is held already.
func (s *shell) holdChange(id, tool string, args map[string]any, files []fileChange, run func(*chatEdit) *mcp.CallToolResult) (*gates.Held, error) {
	rm, label := s.remote, s.remote.assistantLabel(id)
	body, err := json.Marshal([]any{tool, args})
	if err != nil {
		return nil, err
	}
	c := &chatChange{chat: id, size: len(body), asked: time.Now(), run: run}
	ask := graph.InsideCall{Node: tool, Incoming: true, Service: label, Effect: "write", Body: body, Args: listed(args, files)}
	if app := str(args, "app"); app == "" {
		ask.Owner, ask.Summary, ask.About = "shell", str(args, "name"), []string{id}
		ask.Current = func() bool { return rm.canManage(id, "", true) }
		c.what = "a new app, " + ask.Summary
	} else {
		have, ok := s.installed(app)
		if !ok {
			return nil, errTurnReplaced
		}
		host := s.appHost(app) // what is allowed is for the app as it is installed now, and none that takes its place
		ask.Owner, ask.Summary, ask.About = app, have.Name, []string{id, host}
		ask.Current = func() bool { return rm.canManage(id, app, false) && s.appHost(app) == host }
		c.what = "a change to " + app
		if tool == "restore_version" {
			if ask.Args["version"], ask.Args["saved"], err = s.versionNamed(app, str(args, "revision")); err != nil {
				return nil, err
			}
			c.what = app + " back to version " + str(args, "revision")
		}
	}
	r := graph.Inside(ask)
	r.Caller, c.digest = chatCaller(id), r.Digest

	all := &s.chatChanges
	all.mu.Lock()
	defer all.mu.Unlock()
	count, size := 0, c.size
	for _, other := range all.waiting {
		size += other.size
		if other.chat != id {
			continue
		}
		if other.digest == c.digest {
			return other.held, nil
		}
		count++
	}
	if count >= maxChatChanges || size > maxPackage {
		return nil, errors.New(identity.Say("Too many changes wait for the person: they have to decide some of them in {product} first."))
	}
	h := s.srv.HoldInside(r, func(context.Context) *mcp.CallToolResult {
		res := run(&chatEdit{id: id, accepted: true})
		if res.IsError { // the chat's request may have ended
			why := resultText(res)
			s.note(activity{Kind: "app", App: changedApp(r.Owner), Text: fmt.Sprintf("%s's change to %s couldn't be made: %s", label, r.Summary, why), What: "changeFailed", With: []string{label, r.Summary, why}})
		}
		return res
	})
	if h.ID == "" {
		return h, nil
	}
	c.held, all.waiting[h.ID] = h, c
	go func() {
		<-h.Ended()
		all.mu.Lock()
		defer all.mu.Unlock()
		delete(all.waiting, h.ID)
	}()
	return h, nil
}

// listed is what a change's card has of it: the app, the chat's own words, and
// the files that change, never what they hold (serveChange).
func listed(args map[string]any, files []fileChange) map[string]any {
	out := map[string]any{"count": len(files)}
	for _, name := range []string{"app", "name", "note", "revision"} {
		if v := str(args, name); v != "" {
			out[name] = v
		}
	}
	list := make([]any, 0, min(len(files), maxListedFiles))
	for _, f := range files[:cap(list)] {
		list = append(list, map[string]any{"path": f.Path, "status": f.Status, "size": f.Size})
	}
	out["files"] = list
	return out
}

// versionNamed is what the app's version was saved as, and when.
func (s *shell) versionNamed(app, version string) (message, at string, err error) {
	revMu.RLock()
	defer revMu.RUnlock()
	lines, err := logOf(s.data, app)
	if err != nil {
		return "", "", err
	}
	i, _, err := versionAt(s.data, lines, version, "")
	if err != nil {
		return "", "", err
	}
	return textutil.FirstLine(lines[i].Message), lines[i].At.Format(time.RFC3339), nil
}

// of is what of the chat's waits for the person, a line for each, "" for nothing.
func (all *chatChanges) of(chat string) string {
	all.mu.Lock()
	defer all.mu.Unlock()
	var lines []string
	for _, c := range all.waiting {
		if c.chat == chat {
			lines = append(lines, fmt.Sprintf("Waits for the person since %s: %s.\n", c.asked.UTC().Format(time.RFC3339), c.what))
		}
	}
	slices.Sort(lines)
	return strings.Join(lines, "")
}

// serveChange shows the person what a change that waits would do to the app's
// files as they are now: it is tried again.
func (s *shell) serveChange(w http.ResponseWriter, r *http.Request) {
	it, ok := s.srv.ItemOf(r.PathValue("id"), callerOf(r))
	s.chatChanges.mu.Lock()
	c := s.chatChanges.waiting[it.Call]
	s.chatChanges.mu.Unlock()
	if !ok || c == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "no such item"})
		return
	}
	tried := &chatEdit{id: c.chat}
	if res := c.run(tried); res != nil {
		writeJSON(w, http.StatusConflict, map[string]any{"error": resultText(res)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"files": tried.files})
}

const chatPrefix = "chat:"

// chatCaller is the chat id as a caller, at its endpoint and in a rule.
func chatCaller(id string) string { return chatPrefix + id }

// changedApp is the app a chat's change is to, by the owner the gates know it
// by: "" for one that isn't made yet, which is the shell's to make.
func changedApp(owner string) string {
	if owner == "shell" {
		return ""
	}
	return owner
}

// withdrawLocked takes back what the person let a chat do with an app it may no
// longer change, as they removed the chat, chose fewer apps for it or put
// another in the app's place: what waits ends, and what was always allowed goes.
func (rm *remote) withdrawLocked() {
	if rm.s.srv == nil { // nothing is served, so nothing waits
		return
	}
	err := rm.s.srv.Withdraw(func(caller, owner string) bool {
		id, ok := strings.CutPrefix(caller, chatPrefix)
		if !ok || owner == "" {
			return false
		}
		return !rm.canManageLocked(id, changedApp(owner), true)
	})
	if err != nil {
		slog.Warn("AI chats", "err", err)
	}
}
