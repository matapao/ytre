"""Check an installed program on its own loopback listener, without opening a browser."""

from http.client import HTTPConnection
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
from threading import Event, Thread
from urllib.parse import unquote, urlsplit

from identity import read

# DISTRIBUTION is the folder of the one the program was built for, if any.
IDENTITY = read(os.getenv("DISTRIBUTION", ""))
# Where an installed one answers: never a test's port.
RESERVED = {int(i["address"].rpartition(":")[2]) for i in (IDENTITY, read())}


def ready(child):
    # Only this child's post-bind log can authorize using the profile's token.
    # Keep draining the pipe so the server can always log during the checks.
    started = Event()
    address = []

    def read():
        for raw in child.stdout:
            line = raw.decode("utf-8", "replace")
            if not address:
                match = re.search(r'url=http://(127\.0\.0\.1:[1-9][0-9]*)/mcp\b', line)
                if match:
                    address.append(match[1])
                    started.set()
                else:
                    print(line.rstrip(), file=sys.stderr)
        started.set()

    Thread(target=read, daemon=True).start()
    if not started.wait(30) or not address or child.poll() is not None:
        raise SystemExit("The smoke-test shell did not start on its own port.")
    return address[0]


def check(program, work, data, app, child, addr):
    def request(path, *, auth=False, host=None, body=None, denied=False):
        if child.poll() is not None:
            raise SystemExit("The smoke-test shell stopped unexpectedly.")
        conn = HTTPConnection(addr, timeout=10)
        try:
            headers = {"Host": host or addr}
            if auth:
                headers["Authorization"] = "Bearer " + (data / "token").read_text().strip()
            if body is not None:
                headers["Content-Type"] = "application/json"
                conn.request("PUT", path, json.dumps(body), headers)
            else:
                conn.request("GET", path, headers=headers)
            response = conn.getresponse()
            if (denied and not 400 <= response.status < 500) or (not denied and response.status != 200):
                raise SystemExit(f"Unexpected HTTP {response.status} for {path}")
            return response.read()
        finally:
            conn.close()

    request("/")
    apps = json.loads(request("/shell/apps", auth=True))["apps"]
    page = urlsplit(next(a["url"] for a in apps if a["id"] == app))
    if not page.hostname.endswith(".localhost") or page.port != int(addr.split(":")[1]):
        raise SystemExit("The app has no separate origin on the test port.")
    expected = b"<html" if os.getenv("SHIPPED") else b"demo page"
    if expected not in request(page.path, host=page.netloc).lower():
        raise SystemExit("The app page did not load.")
    request(page.path, denied=True)
    if b"claude-code" not in request("/shell/runtimes", auth=True):
        raise SystemExit("Missing runtime")
    request("/shell/apps", denied=True)
    name = os.getenv("NAME")
    if name:
        result = json.loads(request("/shell/name", auth=True, body={"name": name}))
        if result.get("error") or result.get("name") != name:
            raise SystemExit("The menu entry did not take its new name.")
    if sys.platform.startswith("linux"):
        # The launcher beside the program, without a display or a browser: the system's opener gets the open page,
        # which says what it opens on and signs in exactly once.
        launcher = Path(program).resolve().parent / IDENTITY["window"]
        opener = work / "xdg-open"
        opener.write_text(r'''#!/bin/sh
test -z "$ANTHROPIC_API_KEY" && test "$BROWSER" = preferred || exit 1
printf '%s\n' "$1" > "$0.url"
''')
        opener.chmod(0o700)
        # None of the browsers here is a snap, which would get a copy of the page (launcher_test.go).
        (work / "xdg-mime").write_text("#!/bin/sh\n")
        (work / "xdg-mime").chmod(0o700)
        env = dict(os.environ, PATH=str(work) + ":" + os.environ["PATH"], DISPLAY="", WAYLAND_DISPLAY="",
                   BROWSER="preferred", ANTHROPIC_API_KEY="not-for-browser")
        open_page = Path(os.path.abspath(data)) / "open.html"
        for args, then in (([], ""), (["-browser", "-app", app], "app=" + app),
                           ([IDENTITY["scheme"] + ":example"], "add=" + IDENTITY["scheme"] + "%3Aexample")):
            subprocess.run([launcher, "open", "-data", data, "-addr", addr, *args], check=True, timeout=30, env=env)
            page = urlsplit((work / "xdg-open.url").read_text().strip())
            if page.scheme != "file" or unquote(page.path) != str(open_page) or page.query or page.fragment:
                raise SystemExit("The launcher didn't open the open page.")
            script = re.search(r"location\.replace\((\"[^\"]*\")\)", open_page.read_text())
            target = json.loads(script[1]) if script else ""
            match = re.fullmatch(re.escape("http://" + addr + "/#launch=") + "([0-9a-f]{64})(?:&(.*))?", target)
            if not match or (match[2] or "") != then:
                raise SystemExit("The open page doesn't open on what the launcher said.")
            for status in (200, 401):
                conn = HTTPConnection(addr, timeout=10)
                try:
                    conn.request("POST", "/shell/launch", headers={"Authorization": "Bearer " + match[1]})
                    if conn.getresponse().status != status:
                        raise SystemExit("The open page didn't sign in exactly once.")
                finally:
                    conn.close()


def smoke(program, work, addr="127.0.0.1:0"):
    if not re.fullmatch(r"127\.0\.0\.1:[0-9]+", addr) or int(addr.split(":")[1]) in RESERVED:
        raise SystemExit("Use a private test port on 127.0.0.1.")
    os.environ.pop("WEBAPPS_SHELL_APPROVER_TOKEN", None)
    data = Path(os.getenv("DATA") or work / "data")
    app = os.getenv("SHIPPED") or "demo"
    if not os.getenv("SHIPPED"):
        folder = work / "app"
        folder.mkdir()
        (folder / "app.json").write_text('{"id":"demo","name":"Demo","version":"1.0.0","icon":"icon.svg"}')
        (folder / "index.html").write_text("<p>demo page</p>")
        (folder / "icon.svg").write_text('<svg xmlns="http://www.w3.org/2000/svg"/>')
        subprocess.run([program, "install", "-data", data, folder], check=True, timeout=30)

    child = subprocess.Popen([program, "serve", "-data", data, "-addr", addr],
                             stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
    try:
        check(program, work, data, app, child, ready(child))
    finally:
        child.terminate()
        try:
            child.wait(timeout=15)
        except subprocess.TimeoutExpired:
            child.kill()
            child.wait(timeout=5)
            raise SystemExit("The smoke-test shell did not shut down in time.")
    print(f"{IDENTITY['name']} works, with {app}: {program}")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as tmp:
        smoke(sys.argv[1], Path(tmp), *sys.argv[2:])
