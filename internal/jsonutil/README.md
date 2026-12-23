# jsonutil

Reads JSON the same strict way in the graph, the gates and the shell.

**Promises.** Numbers keep every digit. `DecodeObject` and `DecodeCommand` refuse an object with a field twice, at any depth, or one of its own fields spelt two ways. Further in, `id` and `ID` are two fields. `DecodeCommand` also refuses a field it doesn't know, and one of the object's own that is null, so a misspelt edit never passes as approval of the original. `Decode` reads any one value as `encoding/json` does, so a field given twice keeps its last value.

**Proved by** `object_test.go`.
