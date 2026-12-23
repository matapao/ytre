# textutil

Shortens text for activity and tool summaries, and hides Basic credentials in it.

**Promises.** `Clip` never cuts a character in two and marks what it left out. `FirstLine` keeps the first line and marks nothing.

**Doesn't** find every secret. Callers hide fields they know to be secret themselves.

**Proved by** `text_test.go`, and `../graph/safety_test.go` for Basic credentials.
