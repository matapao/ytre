# Running a hub

indre carries streams through NATS. The [deployment tools](../deploy/)
generate a **new** hub identity offline. Use a fresh output directory and keep the account seed offline.
Never regenerate an existing identity to renew a certificate. Give each service only its own credentials.
Limit each shell to its own NATS subjects. Verify CAA restrictions before enabling sealed names.

`-wrap` uses one pinned gateway for encrypted device traffic and standard MCP over HTTPS. It needs
a gateway client certificate and a dedicated scoped signer. Keep legacy enrollment separate.
The browser checks worker digests and trusts the [page host](../cmd/pagehost/) for the initial page.
Run `deploy/pages/build.sh` with `DISTRIBUTION`, the distribution’s folder, `GATEWAY`, the connector zone given to
`deploy`, and the reviewed `sw-*.js` files from supported releases. Deploy only
the printed directory, before distributing new shells. Keep the new worker file beside that directory.

The services log no addresses of who connects. Set `MaxRetentionSec` and `MaxFileSec` in `journald.conf`, so that what else
the server logs, such as sign-ins to the server itself, is deleted after some days.

Only the public enrollment configuration belongs in an installer. Keep private downloads out of the
public list and download directory. Verify file hashes and publish `remote/installers.json` last.
To offer apps to add, put each package in the download directory as `<id>.webapp`, then list it with its
SHA-256 in `remote/webapps.json`. Its `package` is `/<id>.webapp`.
To publish a privacy policy at `/privacy` and terms at `/terms`, put them in `remote/privacy.html` and `remote/terms.html`,
each as one page without scripts.
