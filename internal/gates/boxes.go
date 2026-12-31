package gates

// Outbox, inbox, standing rules and held calls: the state behind the gates.
//
//	caller → Outbox → sent → Inbox → caller
//
// An outbox item is a planned request waiting to be sent; an inbox item is
// what came back, waiting to be delivered, or what is asked from outside,
// waiting to be done. A held call is one call moving through both. Rules
// decide matching items without asking: rules from the graph file are
// configuration and cannot be removed at runtime; rules added by approvers are
// kept in the rules file unless tied to a temporary instance.

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/matapao/ytre/internal/graph"
	"github.com/matapao/ytre/internal/identity"
	"github.com/matapao/ytre/internal/jsonutil"
)

// Flag is what the shell noticed in a request or an answer, for the approver.
type Flag struct {
	Level string `json:"level"` // warn | info
	Text  string `json:"text"`
	Match string `json:"match,omitempty"` // the words that raised it
	Code  string `json:"code,omitempty"`
	Count int    `json:"count,omitempty"`
}

// Received is what came back, as the approver sees it: all of it.
type Received struct {
	IsError bool   `json:"isError,omitempty"`
	Text    string `json:"text"`
	Chars   int    `json:"chars"`
	JSON    bool   `json:"json,omitempty"`
	Digest  string `json:"digest"` // of exactly what would be delivered
	size    int    // its bytes, as JSON
}

// BoxItem is a call waiting in the outbox, or its answer in the inbox, and
// how it was decided.
type BoxItem struct {
	Borrowed    bool           `json:"borrowed,omitempty"`
	ID          string         `json:"id"`
	Box         string         `json:"box"` // outbox | inbox
	Call        string         `json:"call"`
	Node        string         `json:"node"`
	Status      string         `json:"status"` // pending | approved | rejected
	DecidedBy   string         `json:"decidedBy,omitempty"`
	Note        string         `json:"note,omitempty"`
	Edited      bool           `json:"edited,omitempty"`
	Created     time.Time      `json:"created"`
	Decided     time.Time      `json:"decided,omitzero"`
	Request     *graph.Request `json:"request"`
	Content     *Received      `json:"content,omitempty"` // what came back, in the inbox; an incoming request has none
	Flags       []Flag         `json:"flags,omitempty"`
	App         string         `json:"app,omitempty"`      // the app whose turn made the call
	Instance    string         `json:"instance,omitempty"` // the app's allocated connector instance
	Folder      string         `json:"folder,omitempty"`   // the folder that turn works in
	Turn        string         `json:"turn,omitempty"`
	Interrupted bool           `json:"interrupted,omitempty"` // it went, and nothing here says that it was carried out
	AuditFailed bool           `json:"auditFailed,omitempty"`
	InApp       bool           `json:"inApp,omitempty"`   // to an app: its page may approve it (Choices.InApp)
	Settled     *bool          `json:"settled,omitempty"` // whether it arrived, where no answer in the inbox says so: the person's word on an interrupted one
	held        *mcp.CallToolResult
	device      string // the paired device it was decided on
}

// matches reports whether the rule decides the item.
func matches(r *graph.Rule, it *BoxItem) bool {
	o := it.Request
	if r.Decision == "allow" && (it.Borrowed || it.Instance != "" || o.Incoming) && (r.Caller == "" || r.Target == "") {
		return false
	}
	return (r.Caller == "" || r.Caller == o.Caller) && (r.Target == "" || r.Target == o.Target) && r.Box == it.Box && (r.Node == "" || r.Node == "*" || r.Node == it.Node) && (r.Client == "" || r.Client == o.Client) &&
		(r.Digest == "" || r.Digest == o.Digest) && (r.Effect == "" || r.Effect == o.Effect) &&
		(r.Answer == "" || (it.Content != nil && r.Answer == it.Content.Digest))
}

// checkRule says what is wrong with a rule, if anything.
func checkRule(r *graph.Rule) error {
	if r.Box != "outbox" && r.Box != "inbox" {
		return fmt.Errorf("box must be outbox or inbox")
	}
	if r.Decision != "allow" && r.Decision != "deny" {
		return fmt.Errorf("decision must be allow or deny")
	}
	return nil
}

// Held is one call moving through the gates. Tasks, graph_result and
// questions in the client are all views of it.
type Held struct {
	Owner    string
	scope    string // who called
	provider string // the app whose tool it is
	ctx      context.Context
	cancel   context.CancelFunc
	timer    *time.Timer
	ID       string
	Node     string
	Stage    string // in plain words
	Waiting  string // the pending item it waits on, if any
	sending  string // approved outbox item being sent
	Done     bool
	Final    *mcp.CallToolResult
	size     int // of what it was answered, as JSON
	Created  time.Time
	Updated  time.Time
}

// Ended is closed once the call has its result, or nothing more comes of it.
// It is for a call that has an ID.
func (h *Held) Ended() <-chan struct{} { return h.ctx.Done() }

type boxStore struct {
	mu        sync.Mutex
	cond      *sync.Cond
	seq       map[string]int
	items     map[string]*BoxItem
	helds     map[string]*Held // nil once the server closes
	workers   sync.WaitGroup
	fixed     []*graph.Rule               // from the graph file
	rules     []*graph.Rule               // added by approvers
	temporary map[*graph.Rule]func() bool // instance-specific allowances and their withdrawal subscriptions
	choices   map[string]Choices          // the person's, by app (choices.go)
	rulesFile string
	log       string                  // the decision log's file, when kept
	instance  string                  // which server run wrote a log line
	decided   func(BoxItem)           // told of each decision as it is made
	onDeliver map[string]func() error // inbox item -> what delivering it commits
	room      int                     // for what ended calls were answered: maxKeptAnswer
}

// KeepLog appends every decision, sending, ending and rule change to file, one
// JSON object per line: who asked, through what, for what, and what came of it.
// It never holds what a call carried, only its digest. Nothing is ever rewritten, so it serves as the audit trail. The file is
// opened for each line, so it is never held open between decisions.
func (b *boxStore) KeepLog(file string) error {
	if err := appendLine(file, nil); err != nil {
		return err
	}
	b.mu.Lock()
	b.log = file
	b.mu.Unlock()
	return nil
}

// record writes one event to the log; the caller holds the lock.
func (b *boxStore) record(event string, v map[string]any) bool {
	if b.log == "" {
		return true
	}
	v["time"], v["event"], v["server"] = time.Now().UTC().Format(time.RFC3339Nano), event, b.instance
	if err := appendLine(b.log, v); err != nil {
		slog.Error("Could not write to the decision log", "event", event)
		return false
	}
	return true
}

// note is record for a caller without the lock.
func (b *boxStore) note(event string, v map[string]any) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.record(event, v)
}

// about is what the log says of a call: who asked, whose tool it is and what
// the call does there.
func about(r *graph.Request) map[string]any {
	e := map[string]any{"node": r.Node, "client": r.Client, "kind": r.Kind, "service": graph.Redact(r.Service),
		"effect": r.Effect, "request": r.Digest, "askedBy": graph.Redact(r.AskedBy), "owner": r.Owner}
	if o := r.Origin; o != nil {
		e["app"], e["installation"], e["instance"], e["folder"], e["turn"], e["device"] =
			o.App, o.Installation, o.Instance, o.Folder, o.Turn, o.Device
	}
	maps.DeleteFunc(e, func(_ string, v any) bool { return v == "" })
	return e
}

// aboutRule is what the log says of a rule: what it covers, and who it is from.
func aboutRule(r *graph.Rule) map[string]any {
	e := map[string]any{"rule": r.ID, "by": graph.Redact(r.By), "decision": r.Decision, "box": r.Box, "node": r.Node, "client": r.Client,
		"service": graph.Redact(r.Service), "effect": r.Effect, "caller": r.Caller, "target": r.Target, "request": r.Digest, "answer": r.Answer}
	maps.DeleteFunc(e, func(_ string, v any) bool { return v == "" })
	return e
}

// appendLine appends v to file as one line of JSON, creating the file; with v
// nil it only makes sure the file can be written.
func appendLine(file string, v any) error {
	f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600) //nolint:gosec // the log file the shell's owner named
	if err != nil {
		return err
	}
	if v != nil {
		err = json.NewEncoder(f).Encode(v)
	}
	return errors.Join(err, f.Close())
}

func newBoxStore(fixed []graph.Rule) (*boxStore, error) {
	b := &boxStore{
		seq: map[string]int{}, items: map[string]*BoxItem{}, helds: map[string]*Held{},
		onDeliver: map[string]func() error{}, temporary: make(map[*graph.Rule]func() bool), room: maxKeptAnswer,
	}
	b.cond = sync.NewCond(&b.mu)
	for i := range fixed {
		r := fixed[i]
		if err := checkRule(&r); err != nil {
			return nil, fmt.Errorf("rule %d in the graph file: %w", i+1, err)
		}
		r.ID, r.Fixed, r.By = fmt.Sprintf("g-%d", i+1), true, "graph file"
		b.fixed = append(b.fixed, &r)
	}
	return b, nil
}

// Hold puts an item in a box for a held call and moves the call on to wait
// for it, in one step, so nobody sees one without the other.
func (b *boxStore) Hold(h *Held, stage, box string, r *graph.Request, held *mcp.CallToolResult, onDeliver func() error) *BoxItem {
	// Scanning large answers should not block decisions on unrelated calls.
	it := &BoxItem{Box: box, Call: h.ID, Node: r.Node, Status: "pending", Request: r, held: held}
	if o := r.Origin; o != nil {
		it.App, it.Folder, it.Turn = o.App, o.Folder, o.Turn
		it.Instance, it.Borrowed = o.Instance, r.Borrowed()
	}
	if held != nil {
		it.Content, it.Flags = receivedOf(held)
	} else if box == "outbox" {
		it.Flags = outboxFlags(r)
	}

	b.mu.Lock()
	defer b.mu.Unlock()
	if b.helds[h.ID] != h || h.Done {
		return nil
	}
	prefix := map[string]string{"outbox": "ob", "inbox": "ib"}[box]
	b.seq[prefix]++
	it.ID = fmt.Sprintf("%s-%d-%s", prefix, b.seq[prefix], RandID())
	it.Created = time.Now()
	b.items[it.ID] = it
	if onDeliver != nil {
		b.onDeliver[it.ID] = onDeliver
	}
	b.applyRules(it)
	if !r.IsInside() { // no answer of a service says more than that it came
		h.sending = ""
	}
	h.Stage, h.Waiting, h.Updated = stage, it.ID, time.Now()
	b.cond.Broadcast()
	return it
}

// matchingRule returns the first allow unless any rule denies this item.
// Reuse the same precedence for automatic decisions and pending edits.
func (b *boxStore) matchingRule(it *BoxItem) *graph.Rule {
	var allow *graph.Rule
	for _, rules := range [][]*graph.Rule{b.fixed, b.rules} {
		for _, r := range rules {
			if !matches(r, it) {
				continue
			}
			if r.Decision == "deny" {
				return r
			}
			if allow == nil {
				allow = r
			}
		}
	}
	if allow == nil && it.Instance != "" {
		for r := range b.temporary {
			if matches(r, it) {
				return r
			}
		}
	}
	return allow
}

func (b *boxStore) denies(it *BoxItem) bool {
	r := b.matchingRule(it)
	return r != nil && r.Decision == "deny"
}

func (b *boxStore) applyRules(it *BoxItem) {
	r := b.matchingRule(it)
	denied := r != nil && r.Decision == "deny"
	if !denied && it.Box == "inbox" && slices.ContainsFunc(it.Flags, func(f Flag) bool { return f.Level == "warn" }) {
		return
	}
	switch {
	case r != nil:
		r.Uses++
		b.decide(it, !denied, "rule "+r.ID, "", nil)
	case b.chosen(it):
		b.decide(it, true, byChoice, "", nil)
	case it.Box == "inbox" && !it.Borrowed && it.Request.AutoInbox:
		b.decide(it, true, "the app's rule", "", nil)
	}
}

// decide records a decision; the caller holds the lock.
func (b *boxStore) decide(it *BoxItem, approve bool, by, note string, edit *BoxItem) {
	it.Status, it.Decided, it.DecidedBy, it.Note = "rejected", time.Now(), by, note
	var original string
	if it.Content != nil {
		original = it.Content.Digest
	}
	if approve {
		it.Status = "approved"
		if edit != nil {
			it.Request, it.Flags = edit.Request, edit.Flags
			it.held, it.Content, it.Edited = edit.held, edit.Content, true
		}
		if fn := b.onDeliver[it.ID]; fn != nil {
			if err := fn(); err != nil {
				it.held = ErrorResult("No tools added: %v", err)
				it.Content, it.Flags = receivedOf(it.held)
			}
		}
	}
	delete(b.onDeliver, it.ID)
	e := about(it.Request)
	e["item"], e["box"], e["call"], e["status"], e["by"] = it.ID, it.Box, it.Call, it.Status, graph.Redact(by)
	if it.device != "" {
		e["decidedOn"] = it.device
	}
	if original != "" {
		e["answer"] = original
		if it.Edited {
			e["delivered"] = it.Content.Digest
		}
	}
	it.AuditFailed = !b.record("decision", e)
	if b.decided != nil {
		b.decided(*it)
	}
}

// Decide records an approver's decision.
func (b *boxStore) Decide(id string, approve bool, by, note string, edit *string) (*BoxItem, error) {
	return b.resolve(id, approve, decision{By: by, Note: note, Text: edit}, nil, nil)
}

// resolve is the only transition out of pending. Validate everything before
// persisting a rule or publishing an edit. IDs are never reused and an edit
// always ends the decision, including for old clients with no digest.
func (b *boxStore) resolve(id string, approve bool, d decision, replacement *graph.Request, rule *graph.Rule) (*BoxItem, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	it := b.items[id]
	if it == nil {
		return nil, fmt.Errorf("no item %s", id)
	}
	if it.Status != "pending" {
		return nil, fmt.Errorf("%s is already %s", id, it.Status)
	}
	if d.Instance != nil && *d.Instance != it.Instance {
		return nil, errors.New("the connector instance does not match")
	}
	expected := it.Request.Digest
	if it.Content != nil {
		expected = it.Content.Digest
	}
	if d.Digest != "" && d.Digest != expected {
		return nil, errors.New("item changed")
	}
	if d.Text != nil && (!approve || it.Content == nil || b.onDeliver[id] != nil) {
		return nil, errors.New("only an ordinary answer can be edited")
	}
	if replacement != nil && (!approve || it.Box != "outbox" || replacement.Target != it.Request.Target || replacement.Caller != it.Request.Caller) {
		return nil, errors.New("the request changed")
	}
	proposed := *it
	var edit *BoxItem
	if replacement != nil {
		proposed.Request, proposed.Flags = replacement, outboxFlags(replacement)
		edit = &proposed
	} else if d.Text != nil {
		var err error
		if proposed.held, err = edited(it.held, it.Content.Text, *d.Text); err != nil {
			return nil, err
		}
		proposed.Content, proposed.Flags = receivedOf(proposed.held)
		edit = &proposed
	}
	// A denial can have been added during review, or match only the
	// proposed bytes. Neither a one-shot approval nor "always" overrides it.
	if approve && (b.denies(it) || edit != nil && b.denies(edit)) {
		return nil, errors.New("a rule denies this call")
	}
	if rule != nil {
		// "Always" also decides the pending call. Never save or apply
		// a rule that would leave this very call waiting.
		if !matches(rule, it) {
			return nil, errors.New("the rule does not cover this call")
		}
		if it.Instance != "" {
			b.allowInstance(rule, it)
		} else if _, err := b.addRule(*rule); err != nil {
			return nil, err
		}
	}
	it.device = d.device
	b.decide(it, approve, cmp.Or(d.By, "approver"), d.Note, edit)
	b.cond.Broadcast()
	c := *it
	return &c, nil
}

// Wait blocks until the item is decided; it returns whether it was approved
// and what an approved inbox item delivers.
func (b *boxStore) Wait(id string) (bool, *mcp.CallToolResult) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for b.items[id] != nil && b.items[id].Status == "pending" {
		b.cond.Wait()
	}
	it := b.items[id]
	if it == nil {
		return false, nil
	}
	return it.Status == "approved", it.held
}

func (b *boxStore) Get(id string) (BoxItem, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	it, ok := b.items[id]
	if !ok {
		return BoxItem{}, false
	}
	return *it, true
}

// List is the items who ("" the person) may see, oldest first.
func (b *boxStore) List(pendingOnly bool, who string) []*BoxItem {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := []*BoxItem{}
	for _, it := range b.items {
		if (!pendingOnly || it.Status == "pending") && Sees(who, it.App) {
			c := *it
			c.InApp = who != "" && b.answersIn(who, it)
			out = append(out, &c)
		}
	}
	slices.SortFunc(out, func(a, b *BoxItem) int { return a.Created.Compare(b.Created) })
	return out
}

// Settled records the person's word on whether a call cut off as it went
// arrived. Nothing is sent.
func (b *boxStore) Settled(id string, arrived bool) (BoxItem, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	it, ok := b.items[id]
	if !ok || it.Box != "outbox" || it.Status != "approved" || !it.Interrupted {
		return BoxItem{}, false
	}
	if it.Settled != nil {
		return *it, *it.Settled == arrived
	}
	it.Settled = &arrived
	if !b.record("settled", map[string]any{"item": id, "arrived": arrived}) {
		it.AuditFailed = true
	}
	return *it, true
}

// ------------------------------------------------------------ held calls ---

const (
	heldLifetime  = time.Hour
	maxPerCaller  = 128
	maxHeld       = 1024
	maxKeptAnswer = 64 << 20 // bytes, of all finished calls
)

func (b *boxStore) newHeld(node, owner, scope, provider string) *Held {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.helds == nil {
		return &Held{Done: true, Owner: owner, Final: ErrorResult("The shell has stopped.")}
	}
	count := 0
	var oldest, own *Held
	for _, h := range b.helds {
		if h.scope == scope {
			count++
		}
		if !h.Done {
			continue
		}
		if b.sooner(h, oldest) {
			oldest = h
		}
		if h.scope == scope && b.sooner(h, own) {
			own = h
		}
	}
	if count >= maxPerCaller || len(b.helds) >= maxHeld {
		// Under global pressure reuse this caller's own completed slot first,
		// but for one the person may still settle.
		if count >= maxPerCaller || own != nil && !b.unsettled(own) {
			oldest = own
		}
		if oldest == nil {
			return &Held{Done: true, Owner: owner, Final: ErrorResult("Too many pending calls, finish one before starting another.")}
		}
		b.expire(oldest)
	}
	now := time.Now()
	h := &Held{ID: "call-" + RandID(), Node: node, Owner: owner, scope: scope, provider: provider, Created: now, Updated: now}
	h.ctx, h.cancel = context.WithCancel(context.Background())
	b.helds[h.ID] = h
	// The hour is for the person to decide, and for the caller to read what came of it: it starts anew when the call moves on, and doesn't run
	// while the call is at its service, which has a time limit of its own.
	h.timer = time.AfterFunc(heldLifetime, func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		left := heldLifetime - time.Since(h.Updated)
		if !h.Done && h.Waiting == "" {
			left = heldLifetime
		}
		if b.helds[h.ID] == h && left > 0 {
			h.timer.Reset(left)
			return
		}
		b.expire(h)
	})
	return h
}

// Start a worker only while its call is live. Admission and shutdown use
// the same lock, so no worker can start once shutdown begins waiting.
func (b *boxStore) run(h *Held, work func()) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.helds[h.ID] == h && !h.Done {
		b.workers.Go(work)
	}
}

// expire drops both boxes, including callbacks and large answers, and wakes
// any waiter. The caller holds the lock.
func (b *boxStore) expire(h *Held) {
	if b.helds[h.ID] != h {
		return
	}
	h.timer.Stop()
	h.cancel()
	if !h.Done {
		b.record("ended", map[string]any{"call": h.ID, "node": h.Node, "stage": "expired", "isError": true})
	}
	for id, it := range b.items {
		if it.Call != h.ID {
			continue
		}
		if it.Status == "pending" {
			b.decide(it, false, "expired", "", nil)
		}
		delete(b.onDeliver, id)
		delete(b.items, id)
	}
	delete(b.helds, h.ID)
	b.cond.Broadcast()
}

// sending records which item may need a settlement if the call is cut off.
func (b *boxStore) sending(h *Held, id string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.setLocked(h, "sent; waiting for the answer", nil) {
		return false
	}
	h.sending = id
	b.record("sent", map[string]any{"item": id, "call": h.ID, "node": h.Node})
	return true
}

// set moves a held call on, waiting on no item. final ends it.
func (b *boxStore) set(h *Held, stage string, final *mcp.CallToolResult) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.setLocked(h, stage, final)
}

func (b *boxStore) setLocked(h *Held, stage string, final *mcp.CallToolResult) bool {
	if b.helds[h.ID] != h || h.Done {
		return false
	}
	h.Stage, h.Waiting, h.Updated = stage, "", time.Now()
	if final != nil {
		if it := b.items[h.sending]; it != nil {
			it.Interrupted = true
		}
		h.Done, h.Final = true, final
		h.cancel()
		b.record("ended", map[string]any{"call": h.ID, "node": h.Node, "stage": stage, "isError": final.IsError})
		b.keep(h)
	}
	b.cond.Broadcast()
	return true
}

// keep counts what a call that has ended was answered, delivered or not, and
// drops ended calls while there is too much to keep. The caller holds the lock.
func (b *boxStore) keep(h *Held) {
	for _, it := range b.items {
		if it.Call == h.ID && it.Content != nil {
			h.size += it.Content.size
		}
	}
	for {
		kept, oldest := h.size, (*Held)(nil)
		for _, other := range b.helds {
			if !other.Done || other == h {
				continue
			}
			kept += other.size
			if other.size > 0 && b.sooner(other, oldest) {
				oldest = other
			}
		}
		if kept <= b.room || oldest == nil {
			return
		}
		b.expire(oldest)
	}
}

// sooner says whether h, which has ended, makes room for others before than does:
// one that is settled goes first, then the one that ended first. The caller holds
// the lock.
func (b *boxStore) sooner(h, than *Held) bool {
	if than == nil {
		return true
	}
	if open := b.unsettled(h); open != b.unsettled(than) {
		return !open
	}
	return h.Updated.Before(than.Updated)
}

// unsettled says whether h was cut off and the person may still say if it
// arrived. The caller holds the lock.
func (b *boxStore) unsettled(h *Held) bool {
	it := b.items[h.sending]
	return it != nil && it.Interrupted && it.Settled == nil
}

// arrived settles the call of a page's operation, or of the shell's own, that
// succeeded. Whether one that failed arrived is as open as for one that was cut
// off. The caller holds the lock.
func (b *boxStore) arrived(h *Held, answer *mcp.CallToolResult) {
	if it := b.items[h.sending]; it != nil && !answer.IsError {
		arrived := true
		it.Settled, h.sending = &arrived, ""
	}
}

// carriedOut ends a call that has no inbox.
func (b *boxStore) carriedOut(h *Held, final *mcp.CallToolResult) {
	raw, _ := json.Marshal(final) // a large one takes a while
	b.mu.Lock()
	defer b.mu.Unlock()
	if h.Done {
		return
	}
	h.size = len(raw)
	b.arrived(h, final)
	b.setLocked(h, "delivered", final)
}

func (b *boxStore) cancelCall(id, owner, by, reason string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if h := b.helds[id]; h != nil && h.Owner == owner {
		b.cancelLocked(h, by, reason)
	}
}

// cancelAll cancels every call owner has held, as a turn that is stopped does.
func (b *boxStore) cancelAll(owner, by, reason string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, h := range b.helds {
		if h.Owner == owner {
			b.cancelLocked(h, by, reason)
		}
	}
}

func (b *boxStore) cancelLocked(h *Held, by, reason string) {
	if h.Done {
		return
	}
	if it := b.items[h.Waiting]; it != nil && it.Status == "pending" {
		b.decide(it, false, by, "", nil)
	}
	b.setLocked(h, "cancelled", ErrorResult("%s", reason))
}

// withdraw takes back what a caller was let do with what is owner's, where gone
// says so: those of its calls end, and the rules about them go.
func (b *boxStore) withdraw(gone func(caller, owner string) bool) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, h := range b.helds {
		if gone(h.scope, h.provider) {
			b.cancelLocked(h, identity.This.Name, "The permission was withdrawn.")
		}
	}
	return b.dropRules(func(r *graph.Rule) bool { return gone(r.Caller, r.Owner) })
}

func (b *boxStore) Held(id string) (Held, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	h, ok := b.helds[id]
	if !ok {
		return Held{}, false
	}
	return *h, true
}

// Settle waits until the call is done or waits on an item that is still
// pending, and returns a snapshot.
func (b *boxStore) Settle(id string) Held {
	b.mu.Lock()
	defer b.mu.Unlock()
	for {
		h := b.helds[id]
		if h == nil {
			return Held{Done: true, Final: ErrorResult("The call expired.")}
		}
		if h.Done || (h.Waiting != "" && b.items[h.Waiting].Status == "pending") {
			return *h
		}
		b.cond.Wait()
	}
}

// ----------------------------------------------------------------- rules ---

// A named instance lasts at most one server run. "Always" for one of its
// calls lasts only until that instance or its underlying grant is withdrawn.
func (b *boxStore) allowInstance(r *graph.Rule, it *BoxItem) {
	r.ID, r.Created = "i-"+RandID(), time.Now()
	b.temporary[r] = it.Request.OnWithdrawal(func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		b.removeInstanceRule(r, identity.This.Name)
	})
	e := aboutRule(r)
	e["instance"] = it.Instance
	b.record("rule added", e)
}

func (b *boxStore) removeInstanceRule(r *graph.Rule, by string) {
	if stop := b.temporary[r]; stop != nil {
		delete(b.temporary, r)
		stop()
		b.record("rule removed", map[string]any{"rule": r.ID, "by": by})
	}
}

func (b *boxStore) AddRule(r graph.Rule) (*graph.Rule, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.addRule(r)
}

func (b *boxStore) addRule(r graph.Rule) (*graph.Rule, error) {
	if err := checkRule(&r); err != nil {
		return nil, err
	}
	seq := b.seq["r"] + 1
	r.ID, r.Created, r.Uses, r.Fixed = fmt.Sprintf("r-%d", seq), time.Now(), 0, false
	next := append(slices.Clone(b.rules), &r)
	if err := b.saveRules(next, seq); err != nil {
		return nil, err
	}
	b.seq["r"], b.rules = seq, next
	b.record("rule added", aboutRule(&r))
	cp := r
	return &cp, nil
}

func (b *boxStore) RemoveRule(id, by string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	for r := range b.temporary {
		if r.ID == id {
			b.removeInstanceRule(r, by)
			return nil
		}
	}
	for i, r := range b.rules {
		if r.ID == id {
			next := slices.Delete(slices.Clone(b.rules), i, i+1)
			if err := b.saveRules(next, b.seq["r"]); err != nil {
				return err
			}
			b.rules = next
			b.record("rule removed", map[string]any{"rule": id, "by": by})
			return nil
		}
	}
	for _, r := range b.fixed {
		if r.ID == id {
			return fmt.Errorf("%s comes from the graph file; change it there", id)
		}
	}
	return fmt.Errorf("no rule %s", id)
}

func (b *boxStore) Rules() []graph.Rule {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]graph.Rule, 0, len(b.fixed)+len(b.rules)+len(b.temporary))
	for _, rules := range [][]*graph.Rule{b.fixed, b.rules} {
		for _, r := range rules {
			out = append(out, *r)
		}
	}
	for r := range b.temporary {
		out = append(out, *r)
	}
	return out
}

// dropRules removes the rules gone finds. The caller holds the lock.
func (b *boxStore) dropRules(gone func(*graph.Rule) bool) error {
	var kept, dropped []*graph.Rule
	for _, r := range b.rules {
		if gone(r) {
			dropped = append(dropped, r)
		} else {
			kept = append(kept, r)
		}
	}
	if len(dropped) != 0 {
		if err := b.saveRules(kept, b.seq["r"]); err != nil {
			return err
		}
		b.rules = kept
		for _, r := range dropped {
			b.record("rule removed", map[string]any{"rule": r.ID, "by": identity.This.Name})
		}
	}
	for r := range b.temporary {
		if gone(r) {
			b.removeInstanceRule(r, identity.This.Name)
		}
	}
	return nil
}

// LoadRules reads rules saved earlier and keeps saving to the same file.
func (b *boxStore) LoadRules(file string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	raw, err := os.ReadFile(file) //nolint:gosec // the rules file the shell's owner named
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	var saved struct {
		Next    int                `json:"next"`
		Rules   []*graph.Rule      `json:"rules"`
		Choices map[string]Choices `json:"choices"`
	}
	if err == nil {
		if err := json.Unmarshal(raw, &saved); err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
	}
	var loaded []*graph.Rule
	for _, r := range saved.Rules {
		if r == nil || checkRule(r) != nil {
			return fmt.Errorf("invalid rule in %s", file)
		}
		if r.Decision == "allow" && !r.Manual && (r.Caller == "" || r.Target == "") {
			continue // permissions created before identity binding require renewed consent
		}
		loaded = append(loaded, r)
	}
	// Publish the rules and their destination together, only after validation.
	b.rules, b.choices, b.rulesFile = loaded, saved.Choices, file
	b.seq["r"] = max(0, saved.Next-1)
	return nil
}

func (b *boxStore) saveRules(rules []*graph.Rule, seq int) error {
	if b.helds == nil {
		return errors.New("the shell has stopped")
	}
	if b.rulesFile == "" {
		return nil
	}
	f, err := os.CreateTemp(filepath.Dir(b.rulesFile), ".rules-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	err = json.NewEncoder(f).Encode(map[string]any{"next": seq + 1, "rules": rules, "choices": b.choices})
	if err == nil {
		err = f.Sync() // a power cut leaves the rules there were or these, never an empty file
	}
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), b.rulesFile)
}

// --------------------------------------------------- what the approver sees ---

// The approver sees everything the caller could read; long content is
// only flagged.
const longChars = 100000

func receivedOf(r *mcp.CallToolResult) (*Received, []Flag) {
	rc := &Received{IsError: r.IsError}
	all, _ := json.Marshal(r)
	sum := sha256.Sum256(all)
	rc.Digest, rc.size = hex.EncodeToString(sum[:]), len(all)
	texts, odd := readable(r)
	bare, unread := withoutBytes(texts)
	seen, _ := json.Marshal(bare)
	rc.Text = string(seen)
	if text, alone := onlyText(r); alone {
		rc.Text = text
	}
	rc.Chars = utf8.RuneCountInString(rc.Text)
	rc.JSON = json.Valid([]byte(rc.Text))
	flags := inboxFlags(rc)
	if unread > 0 {
		level := "info"
		if odd {
			level = "warn"
		}
		flags = append(flags, Flag{Code: "unread", Count: unread, Level: level, Text: fmt.Sprintf("Holds %d image(s), sound(s) or file(s). Their contents aren't shown here, and nothing checks them.", unread)})
	}
	return rc, flags
}

// readable is r with the bytes that are a text as one, whatever part they came
// in, since whoever gets them can read them. odd says that something is called
// an image or a sound, but is of no such type, and no text either.
func readable(r *mcp.CallToolResult) (_ *mcp.CallToolResult, odd bool) {
	out := *r
	out.Content = slices.Clone(r.Content)
	for i, c := range r.Content {
		part, file, begins := mcp.EmbeddedResource{}, mcp.ResourceContents{}, "" // begins: how its type has to
		switch c := c.(type) {
		case *mcp.ImageContent:
			begins, file.MIMEType, file.Blob, part.Meta, part.Annotations = "image/", c.MIMEType, c.Data, c.Meta, c.Annotations
		case *mcp.AudioContent:
			begins, file.MIMEType, file.Blob, part.Meta, part.Annotations = "audio/", c.MIMEType, c.Data, c.Meta, c.Annotations
		case *mcp.EmbeddedResource:
			if c.Resource != nil {
				part, file = *c, *c.Resource
			}
		}
		if text := textIn(file.MIMEType, file.Blob); text != "" {
			file.Text, file.Blob = text, nil
			part.Resource = &file
			out.Content[i] = &part
		} else if !strings.HasPrefix(strings.ToLower(file.MIMEType), begins) {
			odd = true
		}
	}
	return &out, odd
}

var textType = regexp.MustCompile(`(?i)^\s*(?:text/|[^;]*\b(?:json|xml)\b)`)

// textIn is what data says, where it is a text: of a type that is one, or with
// no control characters but those of lines. Otherwise it is "".
func textIn(kind string, data []byte) string {
	control := func(r rune) bool { return unicode.IsControl(r) && !unicode.IsSpace(r) }
	if !textType.MatchString(kind) && (!utf8.Valid(data) || bytes.ContainsFunc(data, control)) {
		return ""
	}
	return strings.ToValidUTF8(string(data), "\uFFFD")
}

// onlyText is the answer's text, when that is all there is to it: one text,
// and no data beside it but what the text itself says as JSON.
func onlyText(r *mcp.CallToolResult) (string, bool) {
	if len(r.Content) != 1 || len(r.Meta) != 0 {
		return "", false
	}
	t, ok := r.Content[0].(*mcp.TextContent)
	if !ok || len(t.Meta) != 0 || t.Annotations != nil {
		return "", false
	}
	return t.Text, r.StructuredContent == nil || reflect.DeepEqual(r.StructuredContent, dataOf(t.Text))
}

// dataOf is the JSON object a text is, or nil.
func dataOf(text string) any {
	var data map[string]any
	if jsonutil.Decode([]byte(text), &data) != nil || data == nil {
		return nil
	}
	return data
}

// edited is the answer the person wrote in place of was, which they were shown
// as shown: a text, and data again where that was data and theirs is. Where
// they were shown the answer's parts and theirs has parts too, each they left
// is delivered as it came.
func edited(was *mcp.CallToolResult, shown, text string) (*mcp.CallToolResult, error) {
	data, _ := dataOf(text).(map[string]any)
	_, alone := onlyText(was)
	if _, parts := data["content"]; alone || !parts {
		if !alone && data == nil && strings.HasPrefix(strings.TrimSpace(text), "{") {
			return nil, errUnreadable
		}
		r := TextResult(text)
		if was.StructuredContent != nil && data != nil {
			r.StructuredContent = data
		}
		return r, nil
	}
	var before, now mcp.CallToolResult
	if json.Unmarshal([]byte(shown), &before) != nil || json.Unmarshal([]byte(text), &now) != nil {
		return nil, errUnreadable
	}
	left := make([]bool, len(before.Content)) // of each part it had, whether they left it
	for i, c := range now.Content {
		j := 0
		for j < len(left) && (left[j] || !reflect.DeepEqual(before.Content[j], c)) {
			j++
		}
		if j < len(left) {
			now.Content[i], left[j] = was.Content[j], true
		} else if _, unseen := withoutBytes(&mcp.CallToolResult{Content: []mcp.Content{c}}); unseen > 0 {
			return nil, errors.New("an image, a sound or a file can be taken out of the answer, not changed")
		}
	}
	for j, out := range before.Content {
		for k, in := range before.Content {
			if !left[j] && left[k] && reflect.DeepEqual(out, in) && !reflect.DeepEqual(was.Content[j], was.Content[k]) {
				return nil, errors.New("some parts of the answer look the same here, so nothing says which of them was taken out: take out all of those, or none")
			}
		}
	}
	if reflect.DeepEqual(now.Meta, before.Meta) {
		now.Meta = was.Meta
	}
	return &now, nil
}

var errUnreadable = errors.New("the edited answer can't be read: keep the JSON around its parts, or write a text in place of all of it")

var (
	instructionLike = regexp.MustCompile(`(?i)(ignore (all |any )?(previous|prior|above|earlier) (instructions|messages)|disregard (the|your|all) (instructions|rules)|you are now|new instructions|system prompt|<\|?(im_start|system)\|?>|do not (tell|inform) the user|without (asking|telling) the user|call the tool|use the tool|run graph_run|approve (this|it) (automatically|yourself))`)
	emailLike       = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`)
	urlLike         = regexp.MustCompile(`https?://[^\s"'<>)]+`)
	escaped         = regexp.MustCompile(`\\+(?:u[dD][89abAB][0-9a-fA-F]{2}\\+u[dD][c-fC-F][0-9a-fA-F]{2}|u[0-9a-fA-F]{4}|["/bfnrt])`)
)

// plain is a text as the checks read it: what JSON writes with a backslash is
// the character it stands for, however many texts deep, a run of blanks and line
// ends is one blank, and characters nobody sees are left out. Each of those
// would keep a pattern from what it looks for.
func plain(text string) string {
	text = escaped.ReplaceAllStringFunc(text, func(s string) string {
		switch s = strings.TrimLeft(s, `\`); s[0] {
		case 'u':
			var units []uint16 // two are one character
			for unit := range strings.FieldsFuncSeq(s, func(r rune) bool { return r == '\\' }) {
				n, _ := strconv.ParseUint(unit[1:], 16, 16)
				units = append(units, uint16(n))
			}
			return string(utf16.Decode(units))
		case '"', '/':
			return s
		case 'b':
			return "\b"
		}
		return "\n"
	})
	blank := false
	return strings.Map(func(r rune) rune {
		if r >= 0xe0020 && r <= 0xe007e { // a tag, which stands for the character of ASCII it is named after
			r -= 0xe0000
		}
		if unicode.IsSpace(r) {
			if blank {
				return -1
			}
			blank = true
			return ' '
		}
		if r > '~' && unicode.In(r, unicode.Cc, unicode.Cf, unicode.Variation_Selector, unicode.Other_Default_Ignorable_Code_Point) || r < ' ' {
			return -1
		}
		blank = false
		return r
	}, text)
}

func inboxFlags(rc *Received) []Flag {
	var f []Flag
	text := plain(rc.Text)
	if m := instructionLike.FindString(text); m != "" {
		f = append(f, Flag{Code: "instruction", Level: "warn", Text: fmt.Sprintf("This contains text written to instruct an AI assistant (%q). It may try to make the assistant do something you did not ask for. Withhold it, or edit that part out before delivering.", m), Match: m})
	}
	if graph.LooksSecret(text) {
		f = append(f, Flag{Code: "secret", Level: "warn", Text: "This seems to contain a password, key or token. If you deliver it, the assistant can read it."})
	}
	if rc.IsError {
		f = append(f, Flag{Code: "service-error", Level: "info", Text: "The service reported a problem instead of an answer."})
	}
	if n := len(urlLike.FindAllString(text, -1)); n > 0 {
		f = append(f, Flag{Code: "links", Count: n, Level: "info", Text: fmt.Sprintf("Contains %d web link(s). Check where they point before delivering.", n)})
	}
	if n := len(emailLike.FindAllString(text, -1)); n > 0 {
		f = append(f, Flag{Code: "emails", Count: n, Level: "info", Text: fmt.Sprintf("Contains %d email address(es), which is personal data.", n)})
	}
	if rc.Chars > longChars {
		f = append(f, Flag{Code: "long", Count: rc.Chars, Level: "info", Text: fmt.Sprintf("Long: %d characters. The assistant will read it in parts.", rc.Chars)})
	}
	return f
}

func outboxFlags(o *graph.Request) []Flag {
	var f []Flag
	raw, _ := json.Marshal(o.Payload)
	payload := plain(string(raw))
	if o.Secret || graph.LooksSecret(payload) {
		f = append(f, Flag{Code: "sending-secret", Level: "warn", Text: "This would send something that looks like a password, key or token to " + o.Service + "."})
	}
	if n := len(emailLike.FindAllString(payload, -1)); n > 0 {
		f = append(f, Flag{Code: "sending-emails", Count: n, Level: "info", Text: fmt.Sprintf("This shares %d email address(es) with %s.", n, o.Service)})
	}
	if o.Effect == "destructive write" {
		f = append(f, Flag{Code: "destructive", Level: "warn", Text: "This can delete or overwrite data in " + o.Service + ". It may not be possible to undo."})
	}
	return f
}

// ForgetApp is what the boxes keep of an app that starts over (replaced by
// one from elsewhere): what waits for the person is refused, what it made is
// the person's alone from now on, never the new app's, and the rules match
// finds go. The decision log keeps what happened.
func (b *boxStore) ForgetApp(app string, match func(graph.Rule) bool) error {
	if app == "" {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, ok := b.choices[app]; ok {
		if err := b.choose(app, Choices{}); err != nil {
			return err
		}
	}
	caller := "app:" + app
	if err := b.dropRules(func(r *graph.Rule) bool { return r.Caller == caller || match != nil && match(*r) }); err != nil {
		return err
	}
	// Hold checks h.Done under this same lock. A service replying after
	// replacement therefore cannot publish another item under the old ID.
	stop := func(h *Held) {
		if h != nil && !h.Done {
			b.setLocked(h, "withheld", ErrorResult("The app was replaced. The call was stopped."))
		}
	}
	for _, h := range b.helds {
		if h.scope == caller || h.provider == app {
			stop(h)
		}
	}
	for _, it := range b.items {
		if it.App != app && it.Request.Owner != app {
			continue
		}
		stop(b.helds[it.Call])
		it.App = ""
		if it.Status == "pending" {
			b.decide(it, false, identity.This.Name, "its app was replaced by one from elsewhere", nil)
		}
	}
	b.cond.Broadcast()
	return nil
}
