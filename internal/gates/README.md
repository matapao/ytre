# gates

Serves the [graph](../graph/README.md) over MCP and holds every call that leaves the computer until someone who may decide has decided.

Each of the host's MCP endpoints proves who its caller is and hands it to one handler (`MCP`), which serves the caller the view its grant gives. `LocalEndpoint` is the endpoint on the computer: a bearer token, and no OAuth. A client there with a credential of its own, and one that started ytre and talks to it over stdio, gets the whole graph with what else its nodes carry: resources and prompts, and skills, MCP Apps views and tasks when it says it supports them. A turn and an AI chat get tools alone.

A call goes through one pipeline: plan, outbox, send, inbox, deliver. The outbox shows the request as it will be sent. The inbox has the answer until it is delivered. Both wait for the person. A standing rule can decide in either box, and so can the person's choice for an app: what its turns send, or what they get, of a service or of one of its tools. In the person's own conversation with Assistant or Creator, an answer is delivered unless it has a warning on it. While a call waits, the caller gets what its MCP client supports: a task, or an ID to ask again with. With `-ask-in-client`, which is off, a client that says it can ask its user gets the question. The client can be any system, with or without AI.

**Promises**

- A session serves only the caller that opened it, whichever endpoint it comes back at.
- What was approved is what is sent. The person sees all of it but the values of fields named as secrets and the path and query of the service's own address, which are marked as hidden. Where that address has a query, what the call adds to it is hidden too, but not its arguments. The digest they approve covers the whole request, and a change makes a new one. They can change the arguments first: a hidden value they leave as it was goes along. In a list that has one, the value has to be written out if its item changed or moved, or the list got longer or shorter. Only the chain of calls a request is part of is outside the digest: it names this call's run and tool, and has a hash for each call before it, so that a caller can say nothing to the service there.
- An answer is shown as it will be delivered: all of it, or the text alone where the rest says the same. What the person writes in its place is delivered instead. Of an answer in parts, each one they leave is delivered as it came, and an image, a sound or a file can be taken out, not changed. Of those that look the same there, all or none can be. Bytes that are a text, by their type or as they read, are shown and checked as one, whatever they are sent as. Any other image, sound or file goes to the caller as it came: the person is told that it is there, and nothing here checks it.
- What a discovery found comes in once it is delivered. Its answer also has what it couldn't offer, and why. The person sees that where the answer waits for them. What the shell itself asks of a connector waits only with a warning on it.
- A rejected or expired call sends nothing, and an answer that is withheld is never delivered.
- An app's turn sends nothing and gets nothing before the person has chosen that for the app, or decides that call. An app names the tools its turns use, and can ask that the person sees each call to one. It can suggest in `app.json` what else waits and what doesn't, and nothing comes of that until the person takes it. It can't read or change what was chosen.
- A choice is for one app as it is installed, one service with its account as it is shared with the app, and one way, out or in. One for a single tool is for that tool as it is defined, and is stronger. When any of that changes, calls wait again. The app's instances of a service share its account, and so the choice. A choice for a service leaves out what deletes or overwrites. None covers a call the app wants the person to see, or a call or an answer with a warning on it, except the warning that a tool deletes, where the choice is for that tool. A rule that denies is stronger than any choice. Making one lets go what already waits for it.
- An app's page can reject any call of the app's. It approves one only where the person turned that on for the app, only to the app's own tools, and never for good. Nothing shows whether the person did it or the page.
- A call that stays on the person's devices is decided as it is: it can't be edited, and what is sent is the bytes whose SHA-256 was approved. It is an app's turn calling one of the app's operations, or beginning a conversation in a provider's cloud, which no choice covers and which has no answer to wait for.
- A stopped turn ends the calls it had waiting.
- A grant that is withdrawn cuts off the calls that used it.
- A rule covers what it names: the tool, the caller, the target and, for an exact rule, the digest. No rule delivers an answer with a warning on it: text written to instruct an AI assistant, what looks like a key, or an image or a sound of some other type. The checks read what JSON writes with a backslash as the character it stands for, however deep, and are not misled by how a line is broken or by characters nobody sees. They look for known phrases and shapes, so another wording passes.
- Numbers keep their exact value from the caller to the service. An argument given twice is refused.
- A call waits at most an hour for each decision. One that was approved is not cut off by it, but has the time its service is given. 128 calls per caller and 1,024 in all can be held.
- What came of a call can be read for an hour after it ended, unless newer ones need the room: ended calls count among those held, and of what they were answered, delivered or withheld, 64 MiB is kept. The rest of a long answer is kept to be read in parts: the last 200 such answers, and at most 64 MiB.
- When a call went and nothing says that it was carried out, its item is `interrupted`: it was cut off, or an operation answered with an error. For that hour it can be said whether it arrived (`settled`), and until then it is the last to make room for others. An app's page can ask the person; ytre's own page doesn't. An operation that was carried out is settled at once.

**The record.** The shell keeps one log, and lines are only added. The line of a decision has the tool, the service, the effect, who asked, the app, the turn, the device and who decided, with the digests of the request and the answer, never their content. The lines of the sending and the ending name the call. A call that goes past the boxes has one line, and one that a rule lets through as many as any other. If a decision can't be written, the item shows it.

**Relies on** the host for who a request is from (`SetCallers`, `SetMCPAuth`, and the `Caller` each endpoint finds), and on the graph to plan and send.

**Doesn't**

- cover calls made another way: a runtime's built-in tools, the addresses a page is granted and calls directly, or a page's own call to an operation;
- ask about a call to a service the graph file marks as internal. It is in the record;
- hold what an app's page itself gives a turn: the task, its context and the answers of the functions it offered with it;
- tell agent runtimes apart: a choice for an app holds whichever one does its work;
- keep a call, an answer or what it asked over a restart.

**Proved by** `gates_test.go`, `safety_test.go`, `choices_test.go` (what the person chose for an app, and what it doesn't cover), `review_test.go` (what the person sees and changes, the hour, the bounds, the record), `parts_test.go` (answers that aren't text alone, and what a discovery left out), `instances_test.go` and `lifecycle_test.go`, and `../shell/mcp_test.go` for the endpoints and a turn's operations.
