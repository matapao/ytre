# hubconfig

What each service of ytre may say and hear on the NATS hub, in one place for the [deployment tools](../../deploy/README.md) that sign it and the shell that checks it.

A gateway opens streams and hears their replies. Enrollment has a public side that can only ask and a service that can only answer, with subjects of their own for each generation of installers. A shell gets permissions for its own host name as it enrolls, which aren't here.

**Promises.** An unknown role is an error and never an empty permission, which NATS takes as unrestricted. Subjects, queues and roles are published: an installed program asks for them by name.

**Relies on** indre's `transport` for the subjects of the streams.

**Doesn't** sign anything or hold a key.

**Proved by** `permissions_test.go` (an unknown role is an error, and each known one is limited both ways) and `internal/shell/hub_permissions_test.go`, which connects each role to a NATS server and tries what it may and may not do.
