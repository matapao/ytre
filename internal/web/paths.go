package web

import (
	"io/fs"
	"maps"
	"net/http"
	"slices"
)

// What every origin ytre serves has under /.webapps/: the modules any app's
// page imports, its connections, and a device's way to pair and open an app.
const (
	AppModule        = "/.webapps/app.js"        // what most apps use, in one import
	Rooms            = "/.webapps/rooms"         // a page's rooms
	RoomsModule      = "/.webapps/rooms.js"      // their client, which the page imports
	QRModule         = "/.webapps/qr.js"         // what it draws a link's QR code with
	ScreensModule    = "/.webapps/screens.js"    // one app on several screens, which meet in a room
	LayoutModule     = "/.webapps/layout.js"     // how they and the shell's own panes are split
	Operations       = "/.webapps/operations"    // a page's operations
	OperationsModule = "/.webapps/operations.js" // their client
	MLKEMModule      = "/.webapps/mlkem.js"      // what it seals calls with, where the browser has none
	Wires            = "/.webapps/wires"         // an installed app's wires
	WiresModule      = "/.webapps/wires.js"
	ResourcesModule  = "/.webapps/resources.js"
	ActionsModule    = "/.webapps/actions.js"
	Channel          = "/.webapps/channel" // a paired browser's channel through the hub
	Worker           = "/.webapps/worker"  // which worker the page host installs, by its digest
	Reach            = "/.webapps/reach"   // where other devices find an app, for its page on the computer
	Pair             = "/.webapps/pair"
	Start            = "start"            // the home's query with the code it starts with from a home screen
	Wait             = "/.webapps/wait"   // a waiting device hears here the moment it is decided
	Open             = "/.webapps/open/"  // + an app: its home gives a device a pass to it
	Icon             = "/.webapps/icon/"  // + an app: its icon, on its home
	Enter            = "/.webapps/enter"  // the app's own address takes the pass
	Launch           = "/.webapps/launch" // the app's cookie is checked before a page token is given
	// What a device keeps, to open while the computer is away: at its home,
	// and at each app kept on it.
	Keep       = "/.webapps/keep"       // the whole of it there: its files, and their build
	Keeping    = "/.webapps/keeping"    // the page that stores an app's
	KeepModule = "/.webapps/keeping.js" // what that page runs
	Keeper     = "/.webapps/keep.js"    // answers with them while the computer is away
	Drop       = "/.webapps/drop"       // that worker, asked this, drops them and itself
)

// modules are the files of each module.
var modules = map[string]string{
	AppModule: "app.js", RoomsModule: "rooms.js", QRModule: "qr.js", ScreensModule: "screens.js", LayoutModule: "layout.js",
	OperationsModule: "operations.js", MLKEMModule: "mlkem.js",
	WiresModule: "wires.js", ResourcesModule: "resources.js", ActionsModule: "actions.js",
}

// Modules are the paths of every module, in order.
func Modules() []string { return slices.Sorted(maps.Keys(modules)) }

// RoomsClient says whether p is a module of the rooms' client, or of what uses
// it: the one that most apps import, and what brings an app's screens together
// in one. Public pages load them too.
func RoomsClient(p string) bool {
	return p == AppModule || p == RoomsModule || p == QRModule || p == ScreensModule || p == LayoutModule
}

// InstalledModule says whether p is a module of an installed app's page,
// apart from its sockets.
func InstalledModule(p string) bool { return modules[p] != "" && !RoomsClient(p) }

// ServeModules serves each module on mux from files, which has each by its
// file's name.
func ServeModules(mux *http.ServeMux, files fs.FS) {
	for p, file := range modules {
		mux.HandleFunc("GET "+p, module(files, file))
	}
}

func module(files fs.FS, file string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		NoSniff(w.Header())
		Script(w, r, files, file)
	}
}

// Script serves the script files has as file, with the headers w has.
func Script(w http.ResponseWriter, r *http.Request, files fs.FS, file string) {
	b, err := fs.ReadFile(files, file)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	// The response is a fixed, embedded script. The request supplies no bytes.
	// nosemgrep: go.lang.security.audit.xss.no-direct-write-to-responsewriter.no-direct-write-to-responsewriter
	_, _ = w.Write(b)
}
