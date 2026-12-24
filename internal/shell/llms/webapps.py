#!/usr/bin/env python3
"""Checks an app's folder and packs it, or serves it under the same rules as when it is installed.
Python 3.8 or later, nothing else.
  python3 webapps.py APP            check it, and write APP.webapp beside it
  python3 webapps.py APP --serve    http://127.0.0.1:8700/apps/ID/ with the same browser rules. Phones are other tabs or
                                    frames of the SAME browser: a stand-in for /.webapps carries what they say."""
import json, os, re, sys, zipfile
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer

CSP = ("default-src 'self'; base-uri 'self'; form-action 'self'; object-src 'none'; script-src 'self' 'unsafe-inline' "
       "'wasm-unsafe-eval' data: blob:; style-src 'self' 'unsafe-inline' data: blob:; img-src 'self' data: blob:; media-src 'self' "
       "data: blob:; font-src 'self' data: blob:; worker-src 'self' blob:; frame-src 'self' blob:; connect-src 'self' data: blob:")
QR = """export const qrImage = (link) => "data:image/svg+xml," + encodeURIComponent('<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 90 20"><rect width="90" height="20" fill="#fff"/><text x="4" y="14" font-size="9">code here</text></svg>');"""
ROOMS = r"""
export const canSeal = () => false;
export const offer = (href, show) => { const url = new URL(href, location.href).href; queueMicrotask(() => show(url)); return () => {}; };
export const connect = async () => new Rooms();
class Rooms {
  members = []; you = null; leader = 0; room = ""; #on = {}; #wire; #next = 1;
  on(type, fn) { (this.#on[type] ??= new Set()).add(fn); return () => this.#on[type].delete(fn); }
  #tell(type, e) { for (const fn of this.#on[type] ?? []) fn(e); }
  get leading() { return !!this.you && this.leader === this.you.n; }
  #everyone() { this.#wire.postMessage({ k: "members", members: this.members }); this.#tell("members", { members: this.members, leader: 1 }); }
  async open() { const id = Math.random().toString(16).slice(2, 14); return { room: id, owner: "owner", invite: "invite" }; }
  async join(o) {
    if (o.resume) throw new Error("gone");
    this.room = o.room; this.#wire = new BroadcastChannel("room " + o.room);
    const heard = ({ data: m }) => {
      if (m.k === "members" && !this.leading) { this.members = m.members; this.you = m.members.find((x) => x.n === this.you?.n) ?? this.you; this.#tell("members", { members: this.members, leader: 1 }); }
      if (m.k === "join" && this.leading) { const n = ++this.#next; this.members.push({ n, name: "", observer: !!m.observer, connected: true }); this.#wire.postMessage({ k: "in", id: m.id, n }); this.#everyone(); }
      if (m.k === "left" && this.leading) { this.members = this.members.filter((x) => x.n !== m.n); this.#everyone(); }
      if (m.k === "state") { const who = this.members.find((x) => x.n === m.from); if (who) who.state = m.data; this.#tell("state", m); }
      if (m.k === "say" && (m.to === "all" || m.to === this.you?.n || (m.to === "leader" && this.leading))) this.#tell("message", m);
    };
    this.leader = 1;
    if (o.owner) { this.you = { n: 1, name: "", observer: false, connected: true }; this.members = [this.you]; this.#wire.onmessage = heard; }
    else {
      const id = Math.random();
      const n = await new Promise((done, no) => { this.#wire.onmessage = ({ data: m }) => m.k === "in" && m.id === id && done(m.n); this.#wire.postMessage({ k: "join", id, observer: o.observer }); setTimeout(() => no(new Error("nobody")), 3000); });
      this.you = { n, connected: true, observer: !!o.observer }; this.#wire.onmessage = heard;
      const all = new Promise((done) => { const stop = this.on("members", () => { stop(); done(); }); }); await all;
      addEventListener("pagehide", () => this.#wire.postMessage({ k: "left", n }));
    }
    return { room: o.room, resume: "resume", you: this.you, members: this.members, leader: 1 };
  }
  send(data, { to = "all" } = {}) { this.#wire.postMessage({ k: "say", from: this.you.n, to, data }); }
  state(data) { this.you.state = data; const me = this.members.find((x) => x.n === this.you.n); if (me) me.state = data; this.#wire.postMessage({ k: "state", from: this.you.n, data }); }
  end() { this.#wire?.close(); }
}
"""


def files(root):
    for at, dirs, names in os.walk(root):
        dirs[:] = sorted(d for d in dirs if not d.startswith(".") and d not in ("node_modules", "__MACOSX"))
        for name in sorted(names):
            if not name.startswith("."):
                yield os.path.relpath(os.path.join(at, name), root).replace(os.sep, "/")


def check(root):
    wrong, look = [], []
    try:
        with open(os.path.join(root, "app.json"), encoding="utf-8") as f:
            app = json.load(f)
    except (OSError, ValueError) as e:
        sys.exit("app.json: %s" % e)
    every = list(files(root))
    if not re.fullmatch(r"[a-z0-9][a-z0-9-]*", str(app.get("id", ""))) or app.get("id") == "shell":
        wrong.append("app.json: id takes lowercase letters, digits and dashes")
    wrong += ["app.json: %s is missing" % k for k in ("name", "version") if not app.get(k)]
    if "index.html" not in every:
        wrong.append("index.html is missing at the root of the folder")
    if app.get("icon") and app["icon"] not in every:
        wrong.append("the icon %s isn't in the folder" % app["icon"])
    size = sum(os.path.getsize(os.path.join(root, f)) for f in every)
    if size > 512 << 20 or len(every) > 10000:
        wrong.append("at most 512 MB and 10,000 files: this has %d MB in %d" % (size >> 20, len(every)))
    loads = re.compile(r"""(?:<(?:script|img|audio|video|source|iframe|link)\b[^>]{0,300}?\b(?:src|href)\s*=\s*["']?|url\(\s*["']?|\bimport\s*\(?\s*["']|\bfrom\s*["']|importScripts\(\s*["']|\bfetch\(\s*["'`]|new\s+(?:WebSocket|EventSource|Worker)\(\s*["'`])((?:https?:|wss?:)?//[^"'`\s)>]+|/(?!/|\.webapps/|shell/)[A-Za-z0-9_][^"'`\s)>]*)""")
    for f in every:
        if not f.endswith((".html", ".js", ".mjs", ".css")):
            continue
        if "\\" in f or ":" in f:
            wrong.append("%s: no \\ or : in a name" % f)
        with open(os.path.join(root, f), encoding="utf-8", errors="replace") as h:
            text = h.read()
        for m in sorted(set(loads.findall(text)))[:12]:
            wrong.append("%s loads %s: bundle it, and give it a relative path" % (f, m[:90]))
        for what, why in ((r"\bnew Function\(|(?<![\w.$])eval\(", "eval and new Function are blocked"),
                          (r"serviceWorker\.register", "an app has no service worker of its own")):
            if re.search(what, text):
                look.append("%s: %s. Check that nothing depends on it" % (f, why))
    for line in look:
        print("look:", line)
    for line in wrong:
        print("WRONG:", line)
    return app, every, wrong


def serve(root, app):
    base = "/apps/%s/" % app["id"]

    class Handler(SimpleHTTPRequestHandler):
        def __init__(self, *a):
            super().__init__(*a, directory=root)

        def do_GET(self):
            part = self.path.split("?")[0]
            if part in ("/.webapps/rooms.js", "/.webapps/qr.js"):
                body = (ROOMS if "rooms" in part else QR).encode()
                self.send_response(200)
                self.send_header("Content-Type", "text/javascript")
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)
            elif part == "/":
                self.send_response(302)
                self.send_header("Location", base)
                self.end_headers()
            elif not part.startswith(base):
                self.send_error(404)
            else:
                self.path = "/" + self.path[len(base):]
                super().do_GET()

        def do_HEAD(self):
            self.path = "/" + self.path[len(base):] if self.path.startswith(base) else self.path
            super().do_HEAD()

        def end_headers(self):
            self.send_header("Content-Security-Policy", CSP)
            self.send_header("Cache-Control", "no-store")
            super().end_headers()

        def log_message(self, *a):
            pass

    print("http://127.0.0.1:8700" + base, flush=True)
    ThreadingHTTPServer(("127.0.0.1", 8700), Handler).serve_forever()


if __name__ == "__main__":
    if len(sys.argv) < 2:
        sys.exit(__doc__)
    folder = os.path.abspath(sys.argv[1])
    this, names, bad = check(folder)
    if "--serve" in sys.argv:
        serve(folder, this)
    if bad:
        sys.exit("Not packed: %d to put right." % len(bad))
    out = os.path.join(os.path.dirname(folder), this["id"] + ".webapp")
    with zipfile.ZipFile(out, "w", zipfile.ZIP_DEFLATED) as z:
        for name in names:
            z.write(os.path.join(folder, name), name)
    if os.path.getsize(out) > 128 << 20:
        sys.exit("%s is over 128 MB." % out)
    print("Packed %s: %d files, %.1f MB" % (out, len(names), os.path.getsize(out) / 1e6))
