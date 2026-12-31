# graph

The names ytre can call, and what is behind each.

A node is a name with a title, a description, a JSON Schema for its input, annotations, and an output schema where the service has one. It is the shape of an MCP tool. Behind it, and never shown to a caller, is a client and the call to make. A client is one of two kinds ([kinds.go](kinds.go)): an HTTP API or an MCP server, each reached at its address. Neither involves a model.

A name is a set of terms, each of letters from a to z and digits, so `shop_orders` and `orders_shop` are one name. It has at most 56 characters. A node can also open others, or discover them from an MCP server or an OpenAPI description. `Find` searches them all by terms.

What else a node carries is in its `attach`: resources, a prompt, a skill, an MCP Apps view, and whether a call to it that passes no gate may run as a task. The operator's graph file gives it, or an app's `app.json`, which can't name a file on the computer. The gates serve it to MCP clients on this computer.

The graph file, which `-graph` names, is JSON of the type `File` in [graph.go](graph.go). `clients` has the services by name: for each a `kind`, `http` with a `base_url` or `mcp` with a `url`, and if needed a `title`, a `description`, `headers`, a `timeout_sec` and a `zone`, `internal` or `external`. `${NAME}` in an address or a header is a value from the environment. `nodes` has the tools by name: the fields of an MCP tool, `attach`, a `zone` that goes before the client's, and `behind`, which is a `client` with the `call` to make or where to `discover` others, or the nodes it `opens`. `rules` has decisions for the gates that hold until the file is changed. An MCP client on this computer is told the `name` and the `instructions`. An app gives `clients` and `nodes` in the same form, under `graph` in its `app.json`. A zone or a rule has no effect there, and `${NAME}` is sent as it stands.

**Promises**

- `Plan` makes the whole request before anything is sent. What it returns is what goes out and what the person sees, which leaves out only the values of fields named as secrets, here or at the service, and the path and query of the service's own address, with what the call adds to an address that has a query. All of it is marked as hidden. `Inside` makes the same for a call that stays on the person's devices but waits for them, an app's operation, the start of a conversation in a provider's cloud or an AI chat's change to an app: its digest is the SHA-256 of its exact bytes, and the graph never sends it.
- A call can say that its answer is a file (`save`): the whole answer, or a field of it in base64. Where it is to be saved is part of the request the person sees and approves, and isn't sent to the service. The caller's `Origin` saves it.
- A call counts as a read only where the kind can tell, such as an HTTP GET. A service's own word for it isn't enough, but can make a read count as a change.
- A replacement is taken whole or not at all, and so is what a discovery offers. `Outcome.LeftOut` names what it can't offer, and why: an operation of an OpenAPI description that needs what a call can't carry, such as a file or a header of its own, or whose input refers to what the description doesn't have, and a tool whose name or schema the graph can't have. A discovered tool whose name is taken has its source's name added, and is left out if that is taken too.
- No client starts a program. A graph that names one, as an agent runtime or as an MCP server run as a command, is refused.
- A client or node an app adds always goes through the gates. Only the operator's own graph file can mark one as internal.
- Each app and instance has its own session at an MCP server.
- Credentials are added as the request is sent, and are never shown or logged. The digest and a standing permission hold for the credentials of the time, by a hash of them: a new key ends what was allowed with the old one.
- `Review` is what a person who decides sees of JSON data, and `Redact` what a record or a line of progress has: that leaves out also what looks like a key in a text, and all but the host of an address.
- An address is HTTPS, or HTTP on this computer. No redirect is followed: an answer that moves is an error, which says where to when the service holds no key of ours. An answer is at most 16 MiB.
- What an MCP tool answers besides text, such as an image or a link, is in `Outcome.Content` as MCP gives it, and the text says where it was. No address in an answer is opened.
- A call has 60 seconds, or what its client sets in `timeout_sec`, up to 24 hours. A connector added in Settings or by an app's page has 120 seconds.
- A call that comes back to a node it already passed is refused, and so is a chain of more than 8. This works through every MCP server that passes the metadata `webapps/chain` on. An HTTP API gets the chain as a header, but ytre doesn't read it when a call comes back. What came in of a chain goes on as a hash of each part.

**Relies on** indre's `reach` for every connection, and on the [gates](../gates/README.md) to ask before `SendContext`. Where a connection may go is checked here (`ValidateAddress`).

**Doesn't** decide whether a call may be made, or keep anything on disk.

**Proved by** `kinds_test.go`, `channels_test.go`, `registration_test.go`, `safety_test.go` (what is shown and hidden, no redirect followed), `timeout_test.go`, `encoded_test.go`, `request_test.go` and `fuzz_test.go`, and by `../gates/gates_test.go` (a chain of calls, the file's rules) and `../gates/safety_test.go` (what a node carries).
