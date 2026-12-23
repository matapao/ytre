package shell

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/matapao/ytre/internal/drivers"
)

// Hash the session, the driver that issued it and its full audience. An app
// may resume only sessions the driver reported to that app, even after ytre
// restarts. The hash is also what the app calls the session: the driver's own
// ID, which the file holds, would say which driver it is.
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

var sessionName = regexp.MustCompile(`^[0-9a-f]{64}$`)

// issuer is the kind of driver that issued the session spec goes on in, and
// its own ID for it, or "" when none issued it to this audience.
func (ts *turns) issuer(spec turnSpec) (kind, id string) {
	const most = 512
	if sessionName.MatchString(spec.Session) {
		b, _ := readStored(filepath.Join(ts.s.data, "sessions", spec.Session), most)
		spec.driver.Kind, id, _ = strings.Cut(string(b), " ")
		if id == "" || filepath.Base(ts.sessionFile(spec, id)) != spec.Session {
			return "", ""
		}
		return spec.driver.Kind, id
	}
	// An app can have the driver's own ID, from when it was told that. The file may then hold only "1".
	for _, kind := range drivers.Kinds() {
		spec.driver.Kind = kind
		if b, err := readStored(ts.sessionFile(spec, spec.Session), most); err == nil && (string(b) == "1" || string(b) == kind+" "+spec.Session) {
			return kind, spec.Session
		}
	}
	return "", ""
}

// pick is the driver a turn of spec goes to: the first in the person's order
// that can run, the one the person chose for it, or the one that issued its
// session, with its own ID for that.
func (ts *turns) pick(spec turnSpec) (d drivers.Driver, resumes string, err error) {
	issuer := ""
	if spec.Session != "" {
		if issuer, resumes = ts.issuer(spec); issuer == "" {
			return d, "", errors.New("this session is not available in this folder")
		}
	}
	if issuer != "" || spec.Runtime == "" || !ts.s.available() {
		d, err = drivers.Pick(ts.s.order(), issuer)
	} else if d, err = drivers.Pick(ts.s.order(), spec.Runtime); err != nil {
		err = errors.New("the one you chose is off or has no program at its path in Settings")
	}
	return d, resumes, err
}

// rememberSession keeps the session id as the driver of spec told it, and
// gives what its audience calls it, or "".
func (ts *turns) rememberSession(spec turnSpec, id string) string {
	file := ts.sessionFile(spec, id)
	if id == "" || os.MkdirAll(filepath.Dir(file), 0700) != nil || writeStored(file, []byte(spec.driver.Kind+" "+id)) != nil {
		return ""
	}
	return filepath.Base(file)
}

// runsFolder keeps, in ytre's data, what turns keep only while they run:
// scratch folders, and each driver run's own files. A turn writes nothing
// outside the data folder.
const runsFolder = "runs"

func (s *shell) runs() string { return filepath.Join(s.data, runsFolder) }

// mcpURL is ytre's MCP server on loopback, as a driver reaches it with the
// turn's token (mcp.go).
func (s *shell) mcpURL() string { return "http://" + s.addr + "/mcp" }
