package shell

import (
	"cmp"
	"errors"
	"fmt"
	"path/filepath"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/matapao/ytre/internal/identity"
)

// turnEdits lives only on the owner's per-turn MCP server. Its handlers may
// run concurrently. Once the server drains, the turn owns the results.
type turnEdits struct {
	turn       *turn
	mu         sync.Mutex
	seen       map[string]string
	savedApp   string
	savedBuild string
	pending    func() (AppInfo, string, error)
	review     func(*networkChange) bool
	cancelled  <-chan struct{}
}

// A folder is only an import. Existing apps use the version and permission
// checks in deploy, even if the folder happens to have the same app id.
func (e *turnEdits) install(s *shell, folder string) (AppInfo, error) {
	if !filepath.IsAbs(folder) {
		return AppInfo{}, errors.New("the folder must be an absolute path")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	s.storage.mu.Lock()
	defer s.storage.mu.Unlock()
	s.turns.mu.Lock()
	defer s.turns.mu.Unlock()
	app, err := s.applyInstall(folder, folder, installation{kind: "folder", newOnly: true, fromChat: true})
	if err == nil {
		revMu.RLock()
		e.savedApp, e.savedBuild = app.ID, s.appAccess(app.ID).build
		revMu.RUnlock()
	}
	return app, err
}

func (e *turnEdits) currentSave(s *shell) bool {
	if e.savedApp == "" {
		return false
	}
	revMu.RLock()
	defer revMu.RUnlock()
	_, ok := s.installed(e.savedApp)
	return ok && s.appAccess(e.savedApp).build == e.savedBuild
}

func (e *turnEdits) tools(s *shell) []appTool {
	deploy := deployAppDefinition(e.review != nil)
	if id := e.turn.spec.Make; id != "" {
		deploy.Description += " Send all changes for the open app (" + id + ") in one call. They apply when this turn succeeds."
	} else {
		deploy.Description += " Include index.html when creating an app. Before editing, use read_app in this turn."
	}
	return []appTool{
		{tool: readAppDefinition(), run: func(args map[string]any) *mcp.CallToolResult {
			id := str(args, "app")
			if target := e.turn.spec.Make; target != "" && id != target {
				return errorResult("Only the app open in this editor is available.")
			}
			e.mu.Lock()
			defer e.mu.Unlock()
			revMu.RLock()
			defer revMu.RUnlock()
			result := s.readAppTool(args)
			if !result.IsError && e.pending == nil {
				now := s.installedFingerprint(id)
				if previous := e.seen[id]; previous != "" && previous != now {
					delete(e.seen, id)
					return errorResult("The app changed during this turn. Read it again before editing.")
				}
				e.seen[id] = now
			}
			return result
		}},
		{tool: deploy, run: func(args map[string]any) *mcp.CallToolResult {
			e.mu.Lock()
			defer e.mu.Unlock()
			return s.deployTool(appEditor{local: e}, e.turn.spec.ownerLabel(), args)
		}},
	}
}

// Replacing the maker's current working directory while the CLI is still
// running would strand it in the previous version. Finish after it exits.
func (e *turnEdits) queue(s *shell, id string, made bool, save func() (AppInfo, string, error)) *mcp.CallToolResult {
	if made || id != e.turn.spec.Make {
		return errorResult("Edit only the open app using its app id.")
	}
	if e.pending != nil {
		return errorResult("The editor already has a change to save.")
	}
	revMu.RLock()
	defer revMu.RUnlock()
	fingerprint := s.installedFingerprint(id)
	if fingerprint == "" || fingerprint == "unavailable" || (e.seen[id] != "" && e.seen[id] != fingerprint) {
		return errorResult("The app is unavailable or has changed. Read it again.")
	}
	e.seen[id] = fingerprint
	e.pending = save
	return textResult(identity.Say("Changes queued for {product}. They will be saved when this turn finishes successfully."))
}

// finish keeps what a turn in Creator left in the app's folder, as a version
// with the person's words, and then saves the change it sent, over it. before
// is the version the turn began with. An app.json the turn wrote there itself
// that the app can't have, or that reaches what the person hasn't approved, is
// saved like one it sent, after the same checks and their review. Until then,
// and when it is refused, the app has the one from before.
func (e *turnEdits) finish(s *shell, before, words string, succeeded bool) (revision string, err error) {
	id := e.turn.spec.Make
	if !succeeded {
		e.review = nil // nobody is asked after a turn that failed
	}
	var failed []error
	check := func(what string, err error) {
		if err != nil {
			failed = append(failed, fmt.Errorf("%s: %w", what, err))
		}
	}
	putAhead(s.data, appDir(s.data, id))
	revMu.Lock()
	written, readErr := readAppFile(appDir(s.data, id), "app.json")
	mended := false
	if app, ok := s.installed(id); !ok || !mayHave(app, recordOf(s.data, id)) {
		err = mend(s.data, id)
		mended = err == nil
		check("The app.json from before could not be put back", err)
	}
	revision, err = commitLocked(s.data, id, words)
	check("Its changes couldn't be kept as a revision", err)
	if now, _ := newestOf(s.data, id); revision == "" && now != before {
		revision = now // the runtime installed it itself (install_app): its revision is the turn's
	}
	revMu.Unlock()
	if revision != "" || err != nil {
		check("The app's tools could not be loaded", s.reloadApp(id))
	}
	save := func(deploy func() (AppInfo, string, error)) error {
		revMu.RLock()
		e.seen[id] = s.installedFingerprint(id)
		revMu.RUnlock()
		_, saved, err := deploy()
		revision = cmp.Or(saved, revision)
		return err
	}
	if mended {
		err := readErr
		if err == nil {
			err = save(func() (AppInfo, string, error) {
				return s.deployReviewed(appEditor{local: e}, id, false, []deployFile{{Path: "app.json", Text: string(written)}}, nil, words)
			})
		}
		check("Its change to app.json was left out", err)
	}
	if e.pending != nil && succeeded {
		check(identity.Say("{product} could not save the app"), save(e.pending))
	}
	return revision, errors.Join(failed...)
}

// Called with the turn and revision locks held, immediately before staging.
func (e *turnEdits) check(s *shell, id string, made bool) error {
	select {
	case <-e.cancelled:
		return errors.New("the editor has stopped")
	default:
	}
	if target := e.turn.spec.Make; target != "" && (made || id != target) {
		return errors.New("edit only the app open in the editor")
	}
	if seen := e.seen[id]; !made && (seen == "" || seen == "unavailable" || seen != s.installedFingerprint(id)) {
		delete(e.seen, id)
		return errors.New("use read_app to read the current version before editing")
	}
	return nil
}
