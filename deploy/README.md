# deploy

What a distribution's hub needs, for whoever runs one: a tool that makes its keys and settings, the services, and the DNS records. [Running a hub](../guides/running-a-hub/README.md) says how to set the servers up with them.

```sh
go run ./deploy -h
```

The tool runs on a computer without a network and writes a new folder: the settings of the NATS server and of HAProxy, certificates, and for each service the credentials that service needs. It never writes over an earlier one, but for the certificates it renews there. With `-from`, the new folder is for the same hub as an earlier one, with every key and name that computers know it by.

| File | For |
|---|---|
| `haproxy.cfg` | HAProxy, where everyone comes in. The tool fills in the hub's names |
| `nats-server.service` | the NATS server |
| `webapps-gateway.service` | devices' encrypted traffic, forwarded unread |
| `webapps-control-gateway.service` | AI chats' sign-in and MCP, whose TLS ends in it, and with `-wrap` what devices encrypted in the browser |
| `webapps-enroll-service.service` | credentials and a certificate for a new shell |
| `renew-edge.sh` | puts a gateway's renewed certificate from certbot in place after checking it against its key |
| `dns.zone`, `caa.zone`, `certspotter.watchlist` | the records, with example names to replace |
| [pages](pages) | the [page host](../cmd/pagehost/README.md), built from reviewed sources alone, for the distribution's pages domain and the hub's connector zone |

With `-wrap`, the control gateway is the hub's one gateway, and nothing is written for `webapps-gateway.service`, but for an earlier hub that has credentials for it in `gateway`, for a public home. The control gateway signs in to the hub with its credentials, as every gateway does, and shows each computer a certificate of its own. Every installer has the fingerprint of that certificate's key, so another key cuts off every computer that has joined.

There are two CAs. The offline one signs for the hub and for its services, HAProxy among them. The other is the enrollment service's, for computers alone. The certificates that the hub shows, one at the NATS server and one at HAProxy, last 364 days, and the tool renews those with `-renew`, with the same keys and names and by the CA that signed them. The rest last 10 years, and it renews none of them.

**Promises**

- The NATS server listens on its private address, and for its monitoring on the server itself. It takes nobody without a certificate by the offline CA, and says nothing before it has one. Then it asks for credentials.
- HAProxy passes on to the NATS server only whoever has the key of a certificate by the computers' CA. The enrollment service gives each computer one, for the key it has at the hub. Whoever joins has the one in every installer. HAProxy takes TLS 1.3 alone from them, which hides the certificate from the network.
- HAProxy limits how often each computer connects, how many connections it has and how much it sends, and how many come from one address. A computer whose name is in the file `blocked` doesn't get in with its own certificate.
- HAProxy ends the TLS of computers, and sees of them what the NATS server sees. Of what goes to a gateway it reads the name that is asked for, and no more.
- Each service gets only its own credentials, and runs as a user of its own. The account's seed is written apart from them, to be kept offline.
- No service logs the address of who connects: a gateway logs only the address it listens on, HAProxy nothing, and what the NATS server says of one connection is left out of the journal, which needs systemd 253. HAProxy keeps an address in memory until ten minutes after its last connection.
- Only the enrollment settings are public, and those are what an installer carries.
- A gateway or the enrollment service whose connection to the hub is closed for good, as when the hub refuses its sign-in twice in a row, ends with an error, and systemd starts it again.

**Relies on** [hubconfig](../internal/hubconfig/README.md) for what each role may say and hear, on [shell](../internal/shell/README.md) for a computer's certificate and what an installer carries, and on HAProxy 3.0 or later.

**Doesn't**

- take back a computer's credentials at the NATS server. A blocked computer that comes with another certificate, such as the one in every installer, still has its name there;
- renew an identity. A new one means every device pairs again, so a certificate is renewed and an identity is kept;
- choose who may join. A certificate says which computer it is, and anyone who has an installer can get one. What a computer may say and hear is for the NATS server.

The unit names and folders have `webapps` in them, the names the running hub has.

**Proved by** `main_test.go`, which refuses an existing folder and checks each file's permissions and each role's, with and without `-wrap`, makes files again for an earlier hub, renews the certificates of a hub that runs, but not by another hub's CA, and holds what the guide sets up and starts on each server against the services and what the tool made; `haproxy_test.go`, which holds HAProxy's settings against the rest, and where `YTRE_HAPROXY` names its program runs it before a NATS server, both with the settings made here: who gets where, who is refused before the hub hears of it, and the limits, made smaller; and `log_test.go`, which starts a NATS server with the settings made here and checks that each line in its log with an address is one the service leaves out. What a gateway logs is read in `main.go` and indre's transport, not tested.
