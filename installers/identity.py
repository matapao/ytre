"""Read a distribution's identity for the installers and the build.

    python3 -I installers/identity.py overlay OUT [FOLDER] [FILE=PATH...]
                        OUT for go build -overlay OUT: what the program is built with in place of ytre's own, which is
                        FOLDER's identity.json and the icons in its page, and PATH in place of each FILE of the source
    python3 -I installers/identity.py get FIELD [FOLDER]      one value
    python3 -I installers/identity.py fill SRC OUT FOLDER [KEY=VALUE...]
                        SRC with each @FIELD@ of the identity, and each @KEY@, replaced

FOLDER is a distribution's, with its identity.json. Without one, or empty, the names are ytre's own.
internal/identity/identity.go says what each field is, and what it may be.
"""

import json
from pathlib import Path
import sys

ROOT = Path(__file__).resolve().parent.parent
PLAIN = ROOT / "internal/identity/ytre.json"


def read(folder=""):
    text = (Path(folder) / "identity.json" if folder else PLAIN).read_text(encoding="utf-8")
    identity, plain = json.loads(text), json.loads(PLAIN.read_text(encoding="utf-8"))
    if set(identity) != set(plain) or not all(isinstance(v, str) and v.isprintable() and not set(v) & set("\"'`$\\@{}%&<>") for v in identity.values()):
        raise SystemExit(f"{folder}/identity.json needs these fields, each a plain string: {', '.join(plain)}")
    return identity


def overlay(folder="", *more):
    """What go build takes in place of files of the source, each by its path from the source's root."""
    replace = dict(m.split("=", 1) for m in more)
    if folder:
        read(folder)
        folder = Path(folder).resolve()
        replace["internal/identity/ytre.json"] = str(folder / "identity.json")
        for icon in sorted((ROOT / "internal/shell/page").glob("*icon*")):
            if not (folder / "page" / icon.name).is_file():
                raise SystemExit(f"{folder}/page needs {icon.name}")
            replace[f"internal/shell/page/{icon.name}"] = str(folder / "page" / icon.name)
    return json.dumps({"Replace": replace})


def fill(text, identity, **values):
    for key, value in {**{k.upper(): v for k, v in identity.items()}, **values}.items():
        text = text.replace(f"@{key}@", value)
    return text


def main(what, *args):
    if what == "overlay":
        Path(args[0]).write_text(overlay(*args[1:]), encoding="utf-8")
    elif what == "get":
        print(read(*args[1:])[args[0]])
    elif what == "fill":
        src, out, folder, *pairs = args
        text = fill(Path(src).read_text(encoding="utf-8"), read(folder), **dict(p.split("=", 1) for p in pairs))
        Path(out).write_text(text, encoding="utf-8")
    else:
        raise SystemExit(__doc__)


if __name__ == "__main__":
    main(*sys.argv[1:])
