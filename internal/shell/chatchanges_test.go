package shell

import (
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/matapao/ytre/internal/gates"
	"github.com/matapao/ytre/internal/graph"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// chatWith is an AI chat that the person added and approved for the apps.
func (r *remoteEnv) chatWith(label string, create bool, apps ...string) (id string, cs *mcp.ClientSession) {
	r.t.Helper()
	r.s.chatChanges.patience = 10 * time.Second // so a call that waits where it shouldn't fails soon
	id, address := r.addAssistant(label)
	body, _ := json.Marshal(map[string]any{"version": 1, "code": r.s.remote.assistantCode(id), "manage": apps, "create": create})
	if res, b := r.do("POST", "/shell/remote/assistants/"+id+"/approve", string(body), nil); res.StatusCode != 204 {
		r.t.Fatalf("approve %s: %d %s", label, res.StatusCode, b)
	}
	return id, r.chat(address)
}

// page is a change to app's page, and what the chat says of it.
func page(app, text string) map[string]any {
	return map[string]any{"app": app, "note": "a page", "files": []map[string]any{{"path": "index.html", "text": text}}}
}

// asks calls a tool that doesn't wait for the person with its change.
func (r *remoteEnv) asks(cs *mcp.ClientSession, tool string, args map[string]any) (string, bool) {
	r.t.Helper()
	was := r.s.chatChanges.patience
	r.s.chatChanges.patience = 0
	defer func() { r.s.chatChanges.patience = was }()
	return call(r.t, cs, tool, args)
}

// waits calls a tool whose change waits for the person, and is its card.
func (r *remoteEnv) waits(cs *mcp.ClientSession, tool string, args map[string]any) gates.BoxItem {
	r.t.Helper()
	before := r.cards()
	text, bad := r.asks(cs, tool, args)
	if bad || !strings.Contains(text, "Not made yet") {
		r.t.Fatalf("%s didn't wait: %v %s", tool, bad, text)
	}
	for _, it := range r.cards() {
		if !slices.ContainsFunc(before, func(b gates.BoxItem) bool { return b.ID == it.ID }) {
			return it
		}
	}
	r.t.Fatalf("%s waits, and the person isn't asked", tool)
	return gates.BoxItem{}
}

// cards are what waits for the person, the oldest first.
func (r *remoteEnv) cards() []gates.BoxItem {
	r.t.Helper()
	res, b := r.do("GET", "/boxes", "", nil)
	var list []gates.BoxItem
	if res.StatusCode != 200 || json.Unmarshal([]byte(b), &list) != nil {
		r.t.Fatalf("boxes: %d %s", res.StatusCode, b)
	}
	return list
}

// decide gives the person's answer to a card, and waits until its call has ended.
func (r *remoteEnv) decide(it gates.BoxItem, answer, body string) gates.Held {
	r.t.Helper()
	r.s.chatChanges.mu.Lock()
	c := r.s.chatChanges.waiting[it.Call]
	r.s.chatChanges.mu.Unlock()
	if c == nil {
		r.t.Fatalf("%s doesn't wait", it.ID)
	}
	if res, b := r.do("POST", "/boxes/"+it.ID+"/"+answer, body, nil); res.StatusCode != 200 {
		r.t.Fatalf("%s: %d %s", answer, res.StatusCode, b)
	}
	return r.ended(c.held)
}

func (r *remoteEnv) ended(h *gates.Held) gates.Held {
	r.t.Helper()
	select {
	case <-h.Ended():
	case <-time.After(20 * time.Second):
		r.t.Fatal("the call goes on")
	}
	end, _ := r.s.srv.Held(h.ID)
	return end
}

func (r *remoteEnv) text(app string) string {
	b, _ := os.ReadFile(filepath.Join(appDir(r.data, app), "index.html"))
	return string(b)
}

// happened is the newest thing in the person's activity.
func (r *remoteEnv) happened() activity {
	r.s.amu.Lock()
	defer r.s.amu.Unlock()
	return r.s.activities[len(r.s.activities)-1]
}

// An AI chat's change waits in the inbox until the person approves it, also
// after the chat has its answer. Until then nothing of it is kept, and declined
// it is gone.
func TestChatChangeWaits(t *testing.T) {
	r := newRemote(t)
	_, cs := r.chatWith("Claude", false, "demo")
	kept := func() []string {
		var files []string
		for _, folder := range []string{"apps", "blobs", "revisions", "offers"} {
			_ = filepath.WalkDir(filepath.Join(r.data, folder), func(p string, _ fs.DirEntry, _ error) error {
				files = append(files, p)
				return nil
			})
		}
		return files
	}
	was, before := r.text("demo"), kept()

	const secret = "<p>what the chat wrote</p>"
	it := r.waits(cs, "deploy_app", page("demo", secret))
	if o := it.Request; it.Box != "inbox" || !o.Incoming || o.Service != "Claude" || o.Summary != "Demo" || o.Owner != "demo" || o.Effect != "write" {
		t.Errorf("the card: %+v", o)
	}
	args, _ := json.Marshal(it.Request.Arguments)
	if want := `{"app":"demo","count":1,"files":[{"path":"index.html","size":` + strconv.Itoa(len(secret)) + `,"status":"changed"}],"note":"a page"}`; string(args) != want {
		t.Errorf("the card has %s, want %s", args, want)
	}
	if _, b := r.do("GET", "/boxes?all=1", "", nil); strings.Contains(b, "what the chat wrote") {
		t.Error("the list of cards has what the files hold")
	}
	if text, _ := call(t, cs, "list_apps", nil); !strings.Contains(text, "Waits for the person since ") || !strings.Contains(text, ": a change to demo.") {
		t.Errorf("list_apps: %s", text)
	}
	if after := kept(); r.text("demo") != was || !slices.Equal(after, before) {
		t.Fatalf("kept before the person approved it: %v", after)
	}
	access := r.s.appAccess("demo") // the person can bring a backup back meanwhile
	if !access.TryLock() {
		t.Fatal("a change that waits keeps the app")
	}
	access.Unlock()

	// Only the person sees the change, and what it would do to the files.
	var got struct{ Files []fileChange }
	look := "/shell/held/" + it.ID + "/changes"
	if res, b := r.do("GET", look, "", nil); res.StatusCode != 200 || json.Unmarshal([]byte(b), &got) != nil || len(got.Files) != 1 ||
		got.Files[0].Status != "changed" || got.Files[0].Before != was || got.Files[0].After != secret {
		t.Errorf("the comparison: %d %s", res.StatusCode, b)
	}
	if after := kept(); !slices.Equal(after, before) {
		t.Errorf("looking at it kept %v", after)
	}
	for path, header := range map[string]map[string]string{look: r.as("demo", nil), "/boxes/" + it.ID: r.as("demo", nil), "/shell/held/ib-9-x/changes": nil} {
		if res, b := r.do("GET", path, "", header); res.StatusCode != 404 {
			t.Errorf("%s: %d %s", path, res.StatusCode, b)
		}
	}

	// Sent again it is the same change, and the chat learns what came of it.
	if text, bad := r.asks(cs, "deploy_app", page("demo", secret)); bad || !strings.Contains(text, "Not made yet") || len(r.cards()) != 1 {
		t.Errorf("sent again: %v %s, %d cards", bad, text, len(r.cards()))
	}
	again := make(chan *mcp.CallToolResult, 1)
	go func() {
		res, _ := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "deploy_app", Arguments: page("demo", secret)})
		again <- res
	}()
	if end := r.decide(it, "approve", "{}"); end.Final.IsError || r.text("demo") != secret {
		t.Fatalf("approved: %s", textOf(end.Final))
	}
	if res := <-again; res == nil || res.IsError || !strings.Contains(resultText(res), "Deployed") && !strings.Contains(resultText(res), "nothing changed") {
		t.Errorf("sent again: %v", res)
	}
	if did := r.happened(); did.What != "changed" || !slices.Equal(did.With, []string{"Claude", "Demo", "a page"}) {
		t.Errorf("activity: %+v", did)
	}
	if list := r.revisions("demo"); list[0].Message != "Claude: a page" {
		t.Errorf("versions: %+v", list)
	}

	// What changes nothing asks no one. Declined, it is gone.
	if text, bad := call(t, cs, "deploy_app", page("demo", secret)); bad || !strings.Contains(text, "nothing changed") || len(r.cards()) != 0 {
		t.Errorf("no change: %v %s", bad, text)
	}
	at := head(r.data, "demo")
	end := r.decide(r.waits(cs, "deploy_app", page("demo", "declined")), "reject", "{}")
	if !end.Final.IsError || !strings.Contains(textOf(end.Final), "declined") || r.text("demo") != secret || head(r.data, "demo") != at {
		t.Errorf("declined: %s", textOf(end.Final))
	}
	if did := r.happened(); did.What != "changeDeclined" || did.App != "demo" || !slices.Equal(did.With, []string{"Claude", "Demo", "approver"}) {
		t.Errorf("activity: %+v", did)
	}
	if text, _ := call(t, cs, "list_apps", nil); strings.Contains(text, "Waits") {
		t.Errorf("list_apps: %s", text)
	}
}

// Going back to a version waits too, and so does a new app, which the chat may
// change from then on, as the person approves each change.
func TestChatRestoresAndMakes(t *testing.T) {
	r := newRemote(t)
	id, cs := r.chatWith("Claude", true, "demo")
	first, was := head(r.data, "demo"), r.text("demo")
	if text, bad := r.callApproved(cs, "deploy_app", page("demo", "new")); bad {
		t.Fatal(text)
	}
	versions := len(r.revisions("demo"))
	it := r.waits(cs, "restore_version", map[string]any{"app": "demo", "revision": first})
	if a := it.Request.Arguments; a["revision"] != first || a["version"] == "" || a["saved"] == "" || a["count"] != 1.0 {
		t.Errorf("the card: %+v", a)
	}
	if text, _ := call(t, cs, "list_apps", nil); !strings.Contains(text, "demo back to version "+first) {
		t.Errorf("list_apps: %s", text)
	}
	if len(r.revisions("demo")) != versions {
		t.Error("a version before the person approved it")
	}
	if end := r.decide(it, "approve", "{}"); end.Final.IsError || r.text("demo") != was {
		t.Fatalf("back: %s", textOf(end.Final))
	}
	if text, bad := call(t, cs, "restore_version", map[string]any{"app": "demo", "revision": first}); bad || !strings.Contains(text, "nothing changed") {
		t.Errorf("back to what it is: %v %s", bad, text)
	}

	made := r.waits(cs, "deploy_app", map[string]any{"name": "Notes", "files": []map[string]any{{"path": "index.html", "text": "notes"}}})
	if o := made.Request; o.Owner != "shell" || o.Summary != "Notes" || o.Arguments["name"] != "Notes" || o.Arguments["count"] != 2.0 || r.exists("apps", "notes") {
		t.Errorf("a new app: %+v", o)
	}
	if end := r.decide(made, "approve", "{}"); end.Final.IsError || r.text("notes") != "notes" {
		t.Fatalf("made: %s", textOf(end.Final))
	}
	r.s.remote.mu.Lock()
	manage := slices.Clone(r.s.remote.assistants[id].Manage)
	r.s.remote.mu.Unlock()
	if !slices.Equal(manage, []string{"demo", "notes"}) {
		t.Errorf("it manages %v", manage)
	}
	r.waits(cs, "deploy_app", page("notes", "changed"))
}

// What the person always allows is that chat's, that app's and that kind of
// change alone. It ends with the chat, with its permission and with the app, as
// what waits does, and isn't there for a chat gone while ytre didn't run.
func TestChatChangesAlwaysAllowed(t *testing.T) {
	r := newRemote(t)
	const always = `{"scope":"tool"}`
	rules := func() map[string]string {
		_, b := r.do("GET", "/rules", "", nil)
		var list []graph.Rule
		if err := json.Unmarshal([]byte(b), &list); err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, rule := range list {
			out[rule.Caller+" "+rule.Owner+" "+rule.Node] = rule.Service + " " + rule.Summary
		}
		return out
	}
	manages := func(id string, apps ...string) {
		t.Helper()
		r.s.remote.mu.Lock()
		body, _ := json.Marshal(map[string]any{"version": r.s.remote.assistants[id].Version, "manage": apps})
		r.s.remote.mu.Unlock()
		if res, b := r.do("POST", "/shell/remote/assistants/"+id+"/apps", string(body), nil); res.StatusCode != 200 {
			t.Fatalf("its apps: %d %s", res.StatusCode, b)
		}
	}
	one, cs := r.chatWith("One", true, "demo", "other")
	two, other := r.chatWith("Two", false, "demo")
	if end := r.decide(r.waits(cs, "deploy_app", page("demo", "1")), "always", always); end.Final.IsError {
		t.Fatal(textOf(end.Final))
	}
	if text, bad := call(t, cs, "deploy_app", page("demo", "2")); bad || !strings.Contains(text, "Deployed") || r.text("demo") != "2" {
		t.Fatalf("always allowed: %v %s", bad, text)
	}
	first := r.revisions("demo")[1].Hash
	waiting := []gates.BoxItem{
		r.waits(cs, "restore_version", map[string]any{"app": "demo", "revision": first}),
		r.waits(cs, "deploy_app", page("other", "3")),
		r.waits(cs, "deploy_app", map[string]any{"name": "Notes", "files": []map[string]any{{"path": "index.html", "text": "notes"}}}),
		r.waits(other, "deploy_app", page("demo", "3")),
	}
	held := map[string]*gates.Held{}
	r.s.chatChanges.mu.Lock()
	for call, c := range r.s.chatChanges.waiting {
		held[call] = c.held
	}
	r.s.chatChanges.mu.Unlock()
	if want := map[string]string{chatCaller(one) + " demo deploy_app": "One Demo"}; !maps.Equal(rules(), want) {
		t.Fatalf("rules: %v", rules())
	}

	// Without demo and new apps, those end and the rule goes; the others wait on.
	manages(one, "other")
	for _, i := range []int{0, 2} {
		if end := r.ended(held[waiting[i].Call]); !end.Final.IsError || !strings.Contains(textOf(end.Final), "withdrawn") {
			t.Errorf("%s: %+v", waiting[i].Node, end)
		}
	}
	if left := r.cards(); len(left) != 2 || left[0].ID != waiting[1].ID || left[1].ID != waiting[3].ID || len(rules()) != 0 {
		t.Fatalf("left: %d cards, rules %v", len(left), rules())
	}
	if text, bad := call(t, cs, "deploy_app", page("demo", "4")); !bad || r.text("demo") != "2" {
		t.Fatalf("an app taken away: %s", text)
	}

	// Another app in its place is none the person allowed anything for.
	r.decide(waiting[3], "always", always)
	r.waits(other, "restore_version", map[string]any{"app": "demo", "revision": first})
	del, headers := r.deleteRequest("demo")
	if res, b := r.do("DELETE", "/shell/apps/demo", del, headers); res.StatusCode != 204 {
		t.Fatalf("delete: %d %s", res.StatusCode, b)
	}
	if left := r.cards(); len(left) != 1 || left[0].ID != waiting[1].ID || len(rules()) != 0 {
		t.Fatalf("after the app: %d cards, rules %v", len(left), rules())
	}

	// With the chat.
	r.decide(waiting[1], "always", always)
	r.waits(cs, "restore_version", map[string]any{"app": "other", "revision": r.revisions("other")[1].Hash})
	if res, b := r.do("DELETE", "/shell/remote/assistants/"+one, "", nil); res.StatusCode != 204 {
		t.Fatalf("remove: %d %s", res.StatusCode, b)
	}
	if len(r.cards()) != 0 || len(rules()) != 0 {
		t.Fatalf("after the chat: %v %v", r.cards(), rules())
	}

	// As ytre starts, for one that isn't there any more.
	manages(two, "other")
	r.decide(r.waits(other, "deploy_app", page("other", "5")), "always", always)
	state := filepath.Join(r.s.remote.dir, "state.json")
	before, err := readProfileFile(state)
	if err != nil {
		t.Fatal(err)
	}
	_, third := r.chatWith("Three", false, "other")
	r.decide(r.waits(third, "deploy_app", page("other", "6")), "always", always)
	if len(rules()) != 2 {
		t.Fatalf("rules: %v", rules())
	}
	if err := writeAtomic(state, before); err != nil {
		t.Fatal(err)
	}
	if _, err := openRemote(r.s); err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{chatCaller(two) + " other deploy_app": "Two Other"}; !maps.Equal(rules(), want) {
		t.Fatalf("as ytre starts: %v", rules())
	}
}

// What waits and what is always allowed is for the app as it is installed: not
// for another that has its id, even one the chat may change.
func TestChatChangeAnotherApp(t *testing.T) {
	r := newRemote(t)
	_, cs := r.chatWith("Claude", false, "demo")
	first := head(r.data, "demo")
	r.decide(r.waits(cs, "deploy_app", page("demo", "1")), "always", `{"scope":"tool"}`)
	back := r.waits(cs, "restore_version", map[string]any{"app": "demo", "revision": first})
	other := randID()
	app, ok := r.s.installed("demo")
	if err := errors.Join(writeAtomic(installationFile(r.data, "demo"), []byte(other)),
		setMeta(r.data, "demo", func(m *appMeta) { m.Installation = other }), approveReach(r.data, app)); !ok || err != nil || !r.s.activeApp("demo") {
		t.Fatalf("another app in its place: %v %v", ok, err)
	}
	if end := r.decide(back, "approve", "{}"); !end.Final.IsError || !strings.Contains(textOf(end.Final), "no longer allowed") || r.text("demo") != "1" {
		t.Errorf("approved for the app before it: %s", textOf(end.Final))
	}
	r.waits(cs, "deploy_app", page("demo", "2"))
}

// Approved, a change is made with every check again, and the person learns when
// it couldn't be. How much waits has a bound.
func TestChatChangeCheckedAgain(t *testing.T) {
	r := newRemote(t)
	id, cs := r.chatWith("Claude", true, "demo")
	it := r.waits(cs, "deploy_app", page("demo", "late"))
	if res, b := r.do("PUT", "/shell/apps/demo/lock", `{"locked":true}`, nil); res.StatusCode != 200 {
		t.Fatalf("lock: %d %s", res.StatusCode, b)
	}
	if res, b := r.do("GET", "/shell/held/"+it.ID+"/changes", "", nil); res.StatusCode != 409 || !strings.Contains(b, "locked") {
		t.Errorf("the comparison of a locked app: %d %s", res.StatusCode, b)
	}
	if end := r.decide(it, "approve", "{}"); !end.Final.IsError || !strings.Contains(textOf(end.Final), "locked") || r.text("demo") == "late" {
		t.Errorf("a locked app: %s", textOf(end.Final))
	}
	if did := r.happened(); did.What != "changeFailed" || did.App != "demo" || len(did.With) != 3 || did.With[0] != "Claude" || did.With[1] != "Demo" || !strings.Contains(did.With[2], "locked") {
		t.Errorf("activity: %+v", did)
	}

	name := func(i int) map[string]any {
		return map[string]any{"name": "App " + strconv.Itoa(i), "files": []map[string]any{{"path": "index.html", "text": "x"}}}
	}
	for i := range maxChatChanges {
		r.waits(cs, "deploy_app", name(i))
	}
	if text, bad := call(t, cs, "deploy_app", name(maxChatChanges)); !bad || !strings.Contains(text, "Too many changes") {
		t.Errorf("one more: %v %s", bad, text)
	}
	_, second := r.chatWith("Second", true)
	r.waits(second, "deploy_app", name(0))
	r.s.chatChanges.mu.Lock()
	r.s.chatChanges.waiting["large"] = &chatChange{chat: "third", size: maxPackage}
	r.s.chatChanges.mu.Unlock()
	if text, bad := call(t, second, "deploy_app", name(1)); !bad || !strings.Contains(text, "Too many changes") {
		t.Errorf("more than there is room for: %v %s", bad, text)
	}
	if res, b := r.do("DELETE", "/shell/remote/assistants/"+id, "", nil); res.StatusCode != 204 {
		t.Fatalf("remove: %d %s", res.StatusCode, b)
	}
	if left := r.cards(); len(left) != 1 || left[0].Request.Service != "Second" {
		t.Errorf("left: %+v", left)
	}
}
