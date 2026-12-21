# jsonutil

Reads JSON the same strict way in the graph, the gates and the shell.

**Promises.** Numbers keep every digit. `DecodeObject` and `DecodeCommand` refuse an object with a field twice, or a field spelt two ways. `DecodeCommand` also refuses a field it doesn't know and a field that is null, so a misspelt edit never passes as approval of the original. `Decode` reads any one value as `encoding/json` does, so a field given twice keeps its last value.

**Proved by** `object_test.go`.
