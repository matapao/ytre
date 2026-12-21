# gates

Serves the [graph](../graph/README.md) over MCP and holds every call that leaves the computer until someone who may decide has decided.

Each of the host's MCP endpoints proves who its caller is and hands it to one handler (`MCP`), which serves the caller the view its grant gives. `LocalEndpoint` is the endpoint on the computer: a bearer token, and no OAuth.

A call goes through one pipeline: plan, outbox, send, inbox, deliver. The outbox shows the request as it will be sent. The inbox checks the answer, and holds it when it needs a look. A standing rule can decide either one. While a call waits, the caller gets what its MCP client supports: a question, a task, or an ID to ask again with. The client can be any system, with or without AI.

**Promises**

- A session serves only the caller that opened it, whichever endpoint it comes back at.
- What was approved is what is sent. The digest the person approves covers the whole request, and a change makes a new one.
- A rejected or expired call sends nothing, and an answer that is withheld is never delivered.
- An app decides only calls to its own tools. A call on a connector the person shares waits for the person. An app may still reject it.
- A call that stays on the person's devices but waits for them, an app's turn calling an operation that deletes or reaches outside, is decided by the person or the person's rules alone, as it is: it can't be edited, and what is sent is the bytes whose SHA-256 was approved. Its answer goes to the turn with no inbox.
- A stopped turn ends the calls it had waiting.
- A grant that is withdrawn cuts off the calls that used it.
- A rule covers what it names: the tool, the caller, the target and, for an exact rule, the digest. No rule delivers an answer with a warning on it, such as text written to instruct an AI assistant, or what looks like a key.
- Numbers keep their exact value from the caller to the service. An argument given twice is refused.
- A call waits at most an hour. 128 calls per caller and 1,024 in all can be held. The rest of a long answer is kept to be read in parts: the last 200 such answers, and at most 64 MiB.

**The record.** The shell keeps one log, and lines are only added. There is a line for each decision, rule change, sending and ending: the tool, the service, the effect, who asked, the app, the turn, the device and who decided. It has the digest of what was sent, never the content. If a decision can't be written, the item shows it.

**Relies on** the host for who a request is from (`SetCallers`, `SetMCPAuth`, and the `Caller` each endpoint finds), and on the graph to plan and send.

**Doesn't** cover calls made another way: a runtime's built-in tools, or the addresses a page is granted and calls directly. Calls inside the computer pass without a decision, and are in the record.

**Proved by** `gates_test.go`, `safety_test.go`, `instances_test.go` and `lifecycle_test.go`, and `../shell/mcp_test.go` for the endpoints.
