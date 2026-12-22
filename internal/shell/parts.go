package shell

// The parts of ytre the person can do without: Creator, and the drivers
// that may work here. A new ytre starts with none: the person adds apps and
// uses them, and turns on the rest in Settings. Each driver runs from the
// program at its path in Settings, which the person gives, or which ytre looks
// for in the usual places when they turn the driver on without one. Work
// for gen goes to the first driver, in the person's order, that is on and has
// its program (internal/drivers). One in the cloud starts from the program of
// the same maker's driver here.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/matapao/ytre/internal/drivers"
)

// partsFile keeps the person's choice, in the data folder.
const partsFile = "parts.json"

type parts struct {
	Creator bool              `json:"creator"`
	Agents  []string          `json:"agents"`          // the drivers that are on, in the person's order
	Paths   map[string]string `json:"paths,omitempty"` // each driver's program, as the person gave it
	Tasks   map[string]string `json:"tasks,omitempty"` // for a driver that begins by a task the person saved in the cloud, a link to it
}

// startParts gives a profile that was never opened none of the parts. One
// from before there was a choice has no file, and keeps them all: the
// drivers with the programs look finds, as it ran those without asking for
// their paths.
func startParts(data string, look func(kind string) string) error {
	if exists(filepath.Join(data, partsFile)) {
		return nil
	}
	if !exists(filepath.Join(data, "token")) && !exists(filepath.Join(data, "log.jsonl")) {
		return writeParts(data, parts{Agents: []string{}})
	}
	p := parts{Creator: true, Agents: []string{}, Paths: map[string]string{}}
	for _, kind := range drivers.Programs() {
		if path := look(kind); programPath(path) {
			p.Agents, p.Paths[kind] = append(p.Agents, kind), path
		}
	}
	if len(p.Agents) == 0 {
		return nil
	}
	return writeParts(data, p)
}

// readParts is what the person chose. A choice that can't be read turns no
// driver on, as it may have turned one off.
func readParts(data string) parts {
	b, err := os.ReadFile(filepath.Join(data, partsFile)) //nolint:gosec // fixed name inside the selected profile
	if errors.Is(err, fs.ErrNotExist) {
		return parts{Creator: true, Agents: drivers.Programs()}
	}
	var kept parts
	if err != nil || json.Unmarshal(b, &kept) != nil {
		return parts{Agents: []string{}}
	}
	p := parts{Creator: kept.Creator, Agents: []string{}}
	for _, name := range kept.Agents {
		if slices.Contains(drivers.Kinds(), name) && !slices.Contains(p.Agents, name) {
			p.Agents = append(p.Agents, name)
		}
	}
	for name, path := range kept.Paths {
		if slices.Contains(drivers.Programs(), name) && programPath(path) {
			if p.Paths == nil {
				p.Paths = map[string]string{}
			}
			p.Paths[name] = path
		}
	}
	for name, link := range kept.Tasks {
		if drivers.Saved(name) && drivers.TaskOf(link) != "" {
			if p.Tasks == nil {
				p.Tasks = map[string]string{}
			}
			p.Tasks[name] = link
		}
	}
	return p
}

// programPath is a path the person may give for a driver's program: a full
// one, on one line.
func programPath(p string) bool {
	return len(p) <= 4096 && filepath.IsAbs(p) && !strings.ContainsAny(p, "\x00\r\n")
}

func writeParts(data string, p parts) error {
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(data, partsFile), append(b, '\n'))
}

// order is the drivers that are on, in the person's order, each with its
// program.
func (s *shell) order() []drivers.Driver {
	p := readParts(s.data)
	out := make([]drivers.Driver, 0, len(p.Agents))
	for _, kind := range p.Agents {
		out = append(out, drivers.Driver{Kind: kind, Program: p.Paths[drivers.ProgramOf(kind)], Task: p.Tasks[kind]})
	}
	return out
}

// available says whether gen has a driver that can run now.
func (s *shell) available() bool {
	_, err := drivers.Pick(s.order(), "")
	return err == nil
}

// runtimeStatus is a driver as Settings shows it to the person.
type runtimeStatus struct {
	Runtime string `json:"runtime"` // its kind
	Name    string `json:"name"`
	Program string `json:"program"`         // the path the person gave, or ""
	Found   bool   `json:"found"`           // a program is at that path
	Cloud   string `json:"cloud,omitempty"` // for one in the cloud, the name of the driver whose program starts it
	Chat    bool   `json:"chat,omitempty"`  // and whether an AI chat may take part in its turns
	Saved   bool   `json:"saved,omitempty"` // it begins by a task the person saved there
	Task    string `json:"task,omitempty"`  // the link to it they gave
	Detail  string `json:"detail,omitempty"`
	On      bool   `json:"on"`
}

// Runtimes is every driver, as the person set it up, in their order: those
// that are on first.
func (s *shell) Runtimes() []runtimeStatus {
	p := readParts(s.data)
	kinds := slices.Clone(p.Agents)
	for _, kind := range drivers.Kinds() {
		if !slices.Contains(kinds, kind) {
			kinds = append(kinds, kind)
		}
	}
	out := make([]runtimeStatus, 0, len(kinds))
	for _, kind := range kinds {
		st := runtimeStatus{Runtime: kind, Name: drivers.Name(kind), Program: p.Paths[drivers.ProgramOf(kind)], On: slices.Contains(p.Agents, kind),
			Saved: drivers.Saved(kind), Task: p.Tasks[kind]}
		if drivers.Cloud(kind) {
			st.Cloud, st.Chat = drivers.Name(drivers.ProgramOf(kind)), s.remote.takesTurns("")
		}
		if err := (drivers.Driver{Kind: kind, Program: st.Program, Task: st.Task}).Ready(); err != nil {
			st.Detail = err.Error()
		} else {
			st.Found = true
		}
		out = append(out, st)
	}
	return out
}

// partRoutes: PUT /shell/parts {creator?, agents?: {name: on}, paths?: {name:
// path}, tasks?:
// {name: link}, first?: name} changes what it names and answers all of it. A driver
// turned on goes last, and gets the program found for it when none is at its
// path: 404 when there is none. first puts one that is on first. GET /shell/apps tells
// the person's page.
func (s *shell) partRoutes(mux *http.ServeMux) {
	mux.HandleFunc("PUT /shell/parts", s.personal(func(w http.ResponseWriter, r *http.Request) {
		var change struct {
			Creator *bool             `json:"creator"`
			Agents  map[string]bool   `json:"agents"`
			Paths   map[string]string `json:"paths"`
			Tasks   map[string]string `json:"tasks"`
			First   string            `json:"first"`
		}
		if !readObject(w, r, 16<<10, &change) {
			return
		}
		// A turn starts under the same lock, so none starts on a driver as it is turned off.
		lockedReply(w, &s.turns.mu, func() (int, any) {
			p := readParts(s.data)
			if change.Creator != nil {
				p.Creator = *change.Creator
			}
			for name, path := range change.Paths {
				if !slices.Contains(drivers.Programs(), name) {
					return 400, map[string]any{"error": "no such driver"}
				}
				if path = strings.TrimSpace(path); path != "" && !programPath(path) {
					return 400, map[string]any{"error": "give the full path of its program"}
				}
				if p.Paths == nil {
					p.Paths = map[string]string{}
				}
				if path == "" {
					delete(p.Paths, name)
				} else {
					p.Paths[name] = path
				}
			}
			for name, link := range change.Tasks {
				link = strings.TrimSpace(link)
				if !drivers.Saved(name) || link != "" && drivers.TaskOf(link) == "" {
					return 400, map[string]any{"error": "give the link to the saved task"}
				}
				if p.Tasks == nil {
					p.Tasks = map[string]string{}
				}
				if link == "" {
					delete(p.Tasks, name)
				} else {
					p.Tasks[name] = link
				}
			}
			for _, name := range slices.Sorted(maps.Keys(change.Agents)) {
				on := change.Agents[name]
				if !slices.Contains(drivers.Kinds(), name) {
					return 400, map[string]any{"error": "no such driver"}
				}
				if !on && s.turns.worksLocked(name) {
					return 409, map[string]any{"error": fmt.Sprintf("%s is working. Let it finish or stop it first", drivers.Name(name))}
				}
				if kind := drivers.ProgramOf(name); on && drivers.Usable(p.Paths[kind]) != nil {
					path := s.look(kind)
					if !programPath(path) {
						return 404, map[string]any{"error": fmt.Sprintf("%s wasn't found on this computer", drivers.Name(kind))}
					}
					if p.Paths == nil {
						p.Paths = map[string]string{}
					}
					p.Paths[kind] = path
				}
				if on != slices.Contains(p.Agents, name) {
					p.Agents = slices.DeleteFunc(p.Agents, func(a string) bool { return a == name })
					if on {
						p.Agents = append(p.Agents, name)
					}
				}
			}
			if change.First != "" {
				i := slices.Index(p.Agents, change.First)
				if i < 0 {
					return 400, map[string]any{"error": "only a driver that is on goes first"}
				}
				p.Agents = append([]string{change.First}, slices.Delete(p.Agents, i, i+1)...)
			}
			if err := writeParts(s.data, p); err != nil {
				return 500, map[string]any{"error": err.Error()}
			}
			return 200, p
		})
	}))
}
