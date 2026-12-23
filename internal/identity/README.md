# identity

What this build is called on a person's computer, and every name, folder, link and address an installed copy is found by. [identity.go](identity.go) says what each field is.

[ytre.json](ytre.json) has ytre's own plain names. A [distribution](../../distributions/webapps.sh/README.md) has a file with the same fields, and the build puts it in place of that one ([identity.py](../../installers/identity.py)). Texts in Go take the name through `Say`, and the page takes it from its own head.

**Promises.** The names are compiled in. The program never reads them from the network or a folder, so nothing on the computer can rename it. A file with a field that is missing, given twice, unknown or unsafe stops the build ([identity.go](../../installers/identity.go)) and the program. The site, the domain of people's pages and the two policies may be empty, for none. Two distributions share no name, folder, port or link, so both can be installed.

**Doesn't** hold published names, such as the `.webapp` format, paths under `/.webapps/` and the names of events and tools. They are the same in every distribution and stay where they are used.

**Proved by** `identity_test.go` (webapps.sh's names as they were installed, and nothing in common with the plain ones) and [tests.py](../../installers/tests.py) (the installers' names, and the build that stops).
