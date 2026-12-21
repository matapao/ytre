# resources

Keeps track of the instances an app has asked for, such as a session of its own at a connector, and ends them when the app no longer may have them.

An instance belongs to one app, one installation and one random ID. The app gives it a name, which is for people to read. `Lookup` needs all three parts, so a name or an ID from elsewhere finds nothing.

**Promises.** An app has at most 64 instances, and at most 64 requests under way. An ID is never used again. `Retire` ends what the caller picks out, also requests under way and instances that are still being opened. After `Close` nothing can be allocated.

**Relies on** the shell for who the app and installation are, and on the adapter behind each kind to resolve its target and check it again before use.

**Doesn't** open connections or know what a kind is. It keeps nothing when the shell stops.

**Proved by** `resources_test.go`: scope and retirement, the budget under concurrent use, and retiring while an instance opens. The shell's `resources_test.go` tries the 64 requests under way.
