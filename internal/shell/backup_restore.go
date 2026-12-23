package shell

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

type restoreRequest struct {
	Name string `json:"name"`
	Copy string `json:"copy,omitempty"`
}

// A backup is unpacked, and what it replaces backed up, without the turn lock,
// as both can take minutes. Only what works in the app waits meanwhile, or is
// told to try again (replacing).
func (s *shell) restoreBackup(review bool) http.HandlerFunc {
	refuse := func(err error) (int, any) {
		if errors.Is(err, errNotHere) || errors.Is(err, errChanged) {
			return http.StatusConflict, err
		}
		return http.StatusBadRequest, err
	}
	return func(w http.ResponseWriter, r *http.Request) {
		var body restoreRequest
		if !readObject(w, r, 1<<16, &body) {
			return
		}
		id, replaces := r.PathValue("id"), !review && body.Copy == ""
		lockedReply(w, &s.storage.mu, func() (int, any) {
			if code, why := locked(&s.turns.mu, s.admittedUnlocked(r, func(AppInfo) (int, any) {
				if replaces && (s.turns.inUseLocked(id) || !s.appAccess(id).TryLock()) {
					return http.StatusLocked, errBusy
				}
				return 0, nil
			})); code != 0 {
				return code, why
			}
			if replaces {
				defer s.appAccess(id).Unlock()
			}
			work, err := aside(s.data)
			if err != nil {
				return refuse(err)
			}
			defer func() { _ = os.RemoveAll(work) }()
			b, err := s.storage.unpackBackup(work, id, body, review)
			if err != nil {
				return refuse(err)
			}
			if review {
				return 200, map[string]any{"name": b.app.Name, "reaches": reaches(b.app), "digest": b.digest}
			}
			if replaces {
				// Unpacked before this one can push it out of the folder.
				doc := s.state(id)
				doc.mu.Lock()
				defer doc.mu.Unlock()
				if err := s.storage.keepIn(id, metaOf(s.data, id).Storage, false); err != nil {
					return refuse(err)
				}
			}
			return locked(&s.turns.mu, func() (int, any) {
				if code, why := s.checkEditor(r, id); code != 0 {
					return code, why
				}
				app, revision, err := s.storage.publishBackup(b)
				if err != nil {
					return refuse(err)
				}
				s.note(activity{Kind: "app", App: app.ID, Text: "Brought " + app.Name + " back from its folder", What: "broughtBack", With: []string{app.Name}})
				s.storage.changed(app.ID)
				return 200, map[string]any{"revision": revision, "id": app.ID}
			})
		})
	}
}

// unpackedBackup is a backup put together beside its app.
type unpackedBackup struct {
	app     AppInfo
	at      time.Time
	foreign bool     // of another installation: it becomes a copy
	digest  string   // of a foreign one, for the person's review
	files   []string // the app, its folders and its document
}

// Validate the index and the full set of paths before staging any content.
// Review and restore share this check, even though review reads just app.json.
func (k keptApp) validate(p *localFolder, id string) error {
	if k.App != id || len(k.Files) == 0 || len(k.Files)+len(k.Folders) > maxAppEntries {
		return errors.New("the snapshot does not belong to this app or is too large")
	}
	if err := validateKeptFolders(k.Folders); err != nil {
		return err
	}
	has := func(sum string) bool { return isSum(sum) && p.has(blob(sum)) }
	if k.Document != "" && !has(k.Document) {
		return errNotHere
	}
	for _, files := range []map[string]string{k.Files, k.Folders} {
		for rel, sum := range files {
			if !validSnapshotPath(rel) {
				return fmt.Errorf("%s: %w", rel, errFileName)
			}
			if !has(sum) {
				return errNotHere
			}
		}
	}
	return nil
}

// Only a backup of this installation may replace its data. A separate
// review binds confirmation to the index and thus every content hash. It is
// put together in work, which the caller removes, and mu is held.
func (st *storage) unpackBackup(work, id string, req restoreRequest, review bool) (unpackedBackup, error) {
	var b unpackedBackup
	name := req.Name
	folder := metaOf(st.s.data, id).Storage
	if folder == "" || !keptName.MatchString(name) {
		return b, errors.New("no such time it was kept")
	}
	p, err := st.destination(folder, id)
	if err != nil {
		return b, err
	}
	defer func() { _ = p.close() }()
	k, err := readKept(p, name)
	if err != nil {
		return b, errors.New("no such time it was kept")
	}
	if err := k.validate(p, id); err != nil {
		return b, err
	}
	b.at, b.foreign = k.At, !k.belongs(st.owner, st.lineage(id))
	if b.foreign != (review || req.Copy != "") {
		return b, errChanged
	}
	if b.foreign {
		index, err := json.Marshal(k)
		if err != nil {
			return b, err
		}
		sum := sha256.Sum256(index)
		b.digest = hex.EncodeToString(sum[:])
		if !review && req.Copy != b.digest {
			return b, errChanged
		}
	}
	files, folders, document := filepath.Join(work, "app"), filepath.Join(work, "folders"), ""
	budget := maxBackupBytes
	selected := k.Files
	if review {
		if k.Files["app.json"] == "" {
			return b, errNotHere
		}
		selected = map[string]string{"app.json": k.Files["app.json"]}
		budget = maxBackupIndex
	}
	if err := unpack(p, selected, files, &budget); err != nil {
		return b, err
	}
	b.app, err = readApp(files)
	if err != nil || b.app.ID != id {
		return b, errors.New("the saved app has the wrong identity")
	}
	if b.app.byMaker() {
		return b, errMakerLocked
	}
	if review {
		return b, nil
	}
	if err := entryPage(files); err != nil {
		return b, err
	}
	if !b.foreign {
		if !approvedReach(b.app, metaOf(st.s.data, id)) {
			return b, errNewReach
		}
		if err := st.s.validateAppGraph(b.app); err != nil {
			return b, err
		}
	}
	if err := unpack(p, k.Folders, folders, &budget); err != nil {
		return b, err
	}
	if k.Document != "" {
		budget = min(budget, int64(maxState))
		if err := unpack(p, map[string]string{"doc": k.Document}, filepath.Join(work, "state"), &budget); err != nil {
			return b, err
		}
		document = filepath.Join(work, "state", "doc")
		doc, err := os.ReadFile(document) //nolint:gosec // fixed file inside this private restore staging directory
		if err != nil || !json.Valid(doc) {
			return b, errors.New("the saved document is incomplete")
		}
	}
	for _, dir := range []string{"state", "folders", "revisions"} {
		if err := os.MkdirAll(filepath.Join(st.s.data, dir), 0700); err != nil {
			return b, err
		}
	}
	b.files = []string{files, folders, document}
	return b, flushTree(work)
}

// publishBackup puts an unpacked backup in its app's place, or beside it: a copy
// receives a new id, local tool names and fresh history. The turn lock is held.
func (st *storage) publishBackup(b unpackedBackup) (AppInfo, string, error) {
	s, app, files := st.s, b.app, b.files
	revMu.Lock()
	defer revMu.Unlock()
	if metaOf(s.data, app.ID).Locked {
		return app, "", errLocked
	}
	if b.foreign {
		id, err := freeID(s.data, app.ID+"-copy")
		if err != nil {
			return app, "", err
		}
		if err := rewriteManifest(files[0], id, app.Name+" (copy)"); err != nil {
			return app, "", err
		}
		app, err = readApp(files[0])
		if err != nil {
			return app, "", err
		}
		if err := s.validateAppGraph(app); err != nil {
			return app, "", err
		}
		files = append(files, "")
	} else if _, err := commitLocked(s.data, app.ID, "Before going back"); err != nil {
		return app, "", err
	}
	var revision string
	err := publishApp(s.data, app, s, files, func() error {
		var err error
		revision, err = commitLocked(s.data, app.ID, "From the folder: "+b.at.Format(time.RFC3339))
		if err == nil && b.foreign {
			return recordLocalApp(s.data, app.ID, "")
		}
		return err
	}, nil)
	s.published(app.ID, revision, err)
	return app, revision, err
}

// unpack only receives validated paths. The caller owns the private staging
// directory and removes it on all exits.
func unpack(p *localFolder, files map[string]string, to string, budget *int64) error {
	if err := os.MkdirAll(to, 0o700); err != nil {
		return err
	}
	for rel, sum := range files {
		dest := filepath.Join(to, filepath.FromSlash(rel))
		if _, err := os.Lstat(dest); !errors.Is(err, fs.ErrNotExist) {
			return fs.ErrExist
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil { //nolint:gosec // an app's folders hold its page, served as web files
			return err
		}
		r, err := treeFile(p.root, blob(sum))
		if err == nil {
			h := sha256.New()
			limited := &io.LimitedReader{R: r, N: *budget + 1}
			err = writeFile(dest, io.TeeReader(limited, h))
			*budget = limited.N - 1
			if err == nil && (*budget < 0 || hex.EncodeToString(h.Sum(nil)) != sum) {
				err = errors.New("damaged or oversized backup file")
			}
			_ = r.Close()
		}
		if err != nil {
			return err
		}
	}
	return nil
}
