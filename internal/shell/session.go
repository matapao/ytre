package shell

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/matapao/ytre/internal/drivers"
)

// Hash the session, the driver that issued it and its full audience. An app
// may resume only sessions the driver reported to that app, even after ytre
// restarts.
func (ts *turns) sessionFile(spec turnSpec, id string) string {
	keys := []string{spec.driver.Kind, spec.App, spec.Folder, spec.Make, id}
	if ts.s.profile != "" {
		keys = append(keys, ts.s.profile)
	}
	app := spec.App
	if spec.Make != "" {
		app = spec.Make
	}
	if gen := metaOf(ts.s.data, app).Installation; gen != "" {
		keys = append(keys, gen)
	}
	b, _ := json.Marshal(keys)
	h := sha256.Sum256(b)
	return filepath.Join(ts.s.data, "sessions", hex.EncodeToString(h[:]))
}

// issuer is the kind of driver that issued the session spec goes on in, or
// "" when none issued it to this audience.
func (ts *turns) issuer(spec turnSpec) string {
	for _, kind := range drivers.Kinds() {
		spec.driver.Kind = kind
		if b, err := readStored(ts.sessionFile(spec, spec.Session), 1); err == nil && string(b) == "1" {
			return kind
		}
	}
	return ""
}

// pick is the driver a turn of spec goes to: the first in the person's order
// that can run, the one the person chose for it, or the one that issued its
// session.
func (ts *turns) pick(spec turnSpec) (drivers.Driver, error) {
	issuer := ""
	if spec.Session != "" {
		if issuer = ts.issuer(spec); issuer == "" {
			return drivers.Driver{}, errors.New("this session is not available in this folder")
		}
	}
	if issuer != "" || spec.Runtime == "" || !ts.s.available() {
		return drivers.Pick(ts.s.order(), issuer)
	}
	d, err := drivers.Pick(ts.s.order(), spec.Runtime)
	if err != nil {
		return d, errors.New("the one you chose is off or has no program at its path in Settings")
	}
	return d, err
}

func (ts *turns) rememberSession(spec turnSpec, id string) bool {
	if id == "" {
		return false
	}
	file := ts.sessionFile(spec, id)
	return os.MkdirAll(filepath.Dir(file), 0700) == nil && writeStored(file, []byte("1")) == nil
}

// runsFolder keeps, in ytre's data, what turns keep only while they run:
// scratch folders, and each driver run's own files. A turn writes nothing
// outside the data folder.
const runsFolder = "runs"

func (s *shell) runs() string { return filepath.Join(s.data, runsFolder) }

// mcpURL is ytre's MCP server on loopback, as a driver reaches it with the
// turn's token (mcp.go).
func (s *shell) mcpURL() string { return "http://" + s.addr + "/mcp" }
