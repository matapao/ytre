# services

Describes the services that come with ytre: companies, addresses and weather, which need no account, and mail, calendars and accounting, which do. Each is one file, named by its ID. It has the service's address, the values it asks the person for, how it signs in, and the calls it takes.

A description has the form a connection keeps, so the [shell](../shell/README.md) handles these services as it does any other. The person adds one to their own and lets apps use it, or an app registers one as its own.

**Promises.** A description asks only for values it uses, and marks a call as reading only if it is a GET. The address is fixed and https. Whoever asks for a description gets one of their own to change.

**Relies on** the [graph](../graph/README.md) for the form of a call. The shell keeps the values, signs in, and holds what waits for the person.

**Doesn't** give anyone access, and holds no client of its own at a service: where one is needed, it is the person's. It doesn't notice when a service changes.

**Proved by** `services_test.go`, which checks every description, and by the shell's `services_test.go`, which adds each one and builds its every call. No test calls a service.
