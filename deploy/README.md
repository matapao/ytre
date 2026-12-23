# deploy

What a distribution's hub needs, for whoever runs one: a tool that makes its keys and settings, the services, and the DNS records. [Running a hub](../guides/running-a-hub.md) says how to set the servers up with them.

```sh
go run ./deploy -h
```

The tool runs on a computer without a network and writes a new folder: the NATS server's configuration, certificates, and for each service the credentials that service needs. It never writes over an earlier one, but for the certificate it renews there.

| File | For |
|---|---|
| `nats-server.service` | the NATS server |
| `webapps-gateway.service` | devices' encrypted traffic, forwarded unread |
| `webapps-control-gateway.service` | AI chats' sign-in and MCP, whose TLS ends in it, and with `-wrap` what devices encrypted in the browser |
| `webapps-enroll-service.service` | credentials for a new shell |
| `renew-edge.sh` | puts a gateway's renewed certificate from certbot in place after checking it against its key |
| `dns.zone`, `caa.zone`, `certspotter.watchlist` | the records, with example names to replace |
| [pages](pages) | the [page host](../cmd/pagehost/README.md), built from reviewed sources alone, for the distribution's pages domain and the hub's connector zone |

With `-wrap`, the control gateway is the hub's one gateway, and nothing is written for `webapps-gateway.service`. It signs in to the hub with its credentials, as every gateway does, and shows each computer a certificate of its own. Every installer has the fingerprint of that certificate's key, so another key cuts off every computer that has joined.

The hub's NATS certificate lasts 364 days, and the offline CA and the gateway's certificate 10 years. The tool makes them, and renews the first with `-renew`, with the same key and names and by the CA that signed it. It renews no other.

**Promises.** Each service gets only its own credentials, and runs as a user of its own. The account's seed is written apart from them, to be kept offline. No service logs the address of who connects: a gateway logs only the address it listens on, and what the NATS server says of one connection is left out of the journal, which needs systemd 253. Only the enrollment settings are public, and those are what an installer carries. A gateway or the enrollment service whose connection to the hub is closed for good, as when the hub refuses its sign-in twice in a row, ends with an error, and systemd starts it again.

**Relies on** [hubconfig](../internal/hubconfig/README.md) for what each role may say and hear.

**Doesn't** renew an identity. A new one means every device pairs again, so a certificate is renewed and an identity is kept.

The unit names and folders have `webapps` in them, the names the running hub has.

**Proved by** `main_test.go`, which refuses an existing folder and checks each file's permissions and each role's, with and without `-wrap`, renews the certificate of a hub that runs, but not by another hub's CA, and holds what the guide sets up and starts on each server against the services and what the tool made, and `log_test.go`, which starts a NATS server with the settings made here and checks that each line in its log with an address is one the service leaves out. What a gateway logs is read in `main.go` and indre's transport, not tested.
