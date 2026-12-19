# model

A stand-in, on 127.0.0.1, for the services Claude Code and Codex think with. It asks each, once, to run a command, and ends the turn when it has the output. The [test of the Windows package](../test.ps1) uses it to see that a working agent runtime opens no terminal. No model is called, and nothing is signed in.

It is never part of an installer.
