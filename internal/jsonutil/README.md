# jsonutil

Reads JSON the same strict way in the graph, the gates and the shell.

**Promises.** Numbers keep every digit. An object with a field twice is refused. `DecodeCommand` also refuses a field it doesn't know and a field that is null, so a misspelt edit never passes as approval of the original.

**Proved by** `object_test.go`.
