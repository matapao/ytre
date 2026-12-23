# deploy

What a distribution's hub needs, for whoever runs one: a tool that makes its keys and settings, the services, and the DNS records.

```sh
go run ./deploy -h
```

The tool runs on a computer without a network and writes a new folder: the NATS server's configuration, certificates, and for each service the credentials that service needs. It never writes over an earlier one.

| File | For |
|---|---|
| `nats-server.service` | the NATS server |
| `webapps-gateway.service` | devices' encrypted traffic, forwarded unread |
| `webapps-control-gateway.service` | sign-in and MCP over HTTPS, and sealed traffic from devices |
| `webapps-enroll-service.service` | credentials for a new shell |
| `renew-edge.sh` | puts a gateway's renewed certificate from certbot in place after checking it against its key |
| `dns.zone`, `caa.zone`, `certspotter.watchlist` | the records, with example names to replace |
| [pages](pages) | the [page host](../cmd/pagehost/README.md), built from reviewed sources alone, for the distribution's pages domain and the hub's connector zone |

With `-wrap`, the control gateway is the hub's one gateway: it gets a client certificate for the hub, and nothing is written for `webapps-gateway.service`. The hub's NATS certificate lasts 364 days and the offline CA 10 years. The tool makes both and renews neither.

**Promises.** Each service gets only its own credentials, and runs as a user of its own. The account's seed is written apart from them, to be kept offline. No service logs the address of who connects: a gateway logs only the address it listens on, and what the NATS server says of one connection is left out of the journal, which needs systemd 253. Only the enrollment settings are public, and those are what an installer carries. A gateway or the enrollment service whose connection to the hub is closed for good ends with an error, and systemd starts it again.

**Relies on** [hubconfig](../internal/hubconfig/README.md) for what each role may say and hear.

**Doesn't** renew an identity. A new one means every device pairs again, so a certificate is renewed and an identity is kept.

The unit names and folders have `webapps` in them, the names the running hub has.

**Proved by** `main_test.go`, which refuses an existing folder and checks each file's permissions and each role's, with and without `-wrap`, and `log_test.go`, which starts a NATS server with the settings made here and checks that each line in its log with an address is one the service leaves out. What a gateway logs is read in `main.go` and indre's transport, not tested.
