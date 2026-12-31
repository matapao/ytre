# Running a hub

A hub lets people reach their own computer from anywhere. Each computer connects out to it, and devices and AI chats
come in through its gateways. It takes two Linux servers on a private network, a domain, and a computer with this
repository, Go and Python 3 to build what the servers run. [deploy](../../deploy/README.md) has the tool that makes the
keys and settings, the services, and the DNS records with example names. `infra.example` stands for your domain here.

## Choose how devices connect

A hub is made in one of two ways, and an installer follows the hub it is built for.

| | Without `-wrap` | With `-wrap` |
| --- | --- | --- |
| Before it connects, a device | installs the computer’s own certificate | opens a page from the page host |
| What the device sends | passes the data gateway unread | is encrypted in the browser, and passes the control gateway unread |
| It needs | nothing more | another domain, for people’s pages, and a [page host](../../cmd/pagehost/README.md) |
| It has no | | public home |

Either way, the control gateway can read what AI chats send and get.

## The servers and their names

| Server | Runs | Open to the internet |
| --- | --- | --- |
| The gateway’s | HAProxy, `webapps-control-gateway` and, without `-wrap`, `webapps-gateway` | port 443 |
| The hub’s | `nats-server` and `webapps-enroll-service` | nothing |

Everyone comes in at HAProxy, which goes by the name they ask for. A device or an AI chat goes on to a gateway, and
HAProxy reads nothing of it. A computer has to show the certificate that the hub gave it as it joined. HAProxy limits
how often each computer connects and how much it sends, and goes on to the NATS server with a certificate of its own.
The NATS server takes nobody without one, and then asks each computer for its key.

Put both servers on a private network, and let only the gateway’s reach port 4222 on the hub’s. Debian 13 has what they
need: HAProxy 3.0 or later for the gateway’s, and for the hub’s systemd 253 or later, which keeps addresses out of its
log.

| Name | Leads to | Its certificate |
| --- | --- | --- |
| `hub.infra.example` | the hub, for computers | from the tool’s own CA |
| `*.c.infra.example` | the control gateway | from certbot, as `webapps-control` |
| `pair.infra.example`, without `-wrap` | the data gateway | from certbot, as `webapps-data` |
| `*.d.infra.example`, without `-wrap` | the data gateway | each computer’s own |
| `*.p.example`, with `-wrap` | the page host | whatever ends TLS before the page host |

All of them but the page host’s have the gateway’s server’s address.
[dns.zone](../../deploy/dns.zone) and [caa.zone](../../deploy/caa.zone) have the records, except the page host’s, which
depend on where it runs. Publish the CAA records before any computer joins, those for `d` first: a public certificate
for a name under `d` would let its holder pose as someone’s computer.
[certspotter.watchlist](../../deploy/certspotter.watchlist) has the domains to look for in the public logs of certificates.

## Make the keys

Build the tool with `go build -o hub-keys ./deploy` in the repository. Take it to a computer without a network, and run
it there in one of these two ways:

```sh
./hub-keys -out hub -domain infra.example -private-ip 10.0.0.2
./hub-keys -out hub -domain infra.example -private-ip 10.0.0.2 -wrap p.example
```

`-private-ip` is the hub’s server’s address on the private network. `-wrap` takes the domain that is `pages` in the
distribution’s `identity.json`. `-connector-zone` takes another domain than `c.infra.example`, and `-apex` puts the hub
at `infra.example` itself.

| In `hub` | Goes to |
| --- | --- |
| `haproxy`, `control-gateway` and, without `-wrap`, `gateway` | the gateway’s server |
| `nats` and `enroll-service` | the hub’s server |
| `installer/enroll.json` | the [builds](../making-a-release/README.md) that are to use this hub |
| `offline` | no server |

Keep two copies of the whole folder offline, and none in the repository. All of it but `enroll.json` is secret. A hub
made anew is another hub: every computer joins it again and every device pairs again, so never make one to renew a
certificate. For another private address, or for what a later version of the tool makes, start from the folder you have:

```sh
./hub-keys -out hub-new -from hub -private-ip 10.0.0.2
```

It is the same hub, with every key and name that computers know it by, and the folder you had is left as it was. The
next time, start from the new one, which can have a key that the first one lacks. A program that was built with an
`enroll.json` without `door` can’t come in at HAProxy. Built again with the new one, it gets a certificate by itself,
and the computer keeps its name and its devices. Set the servers up before people get that program. What you changed in
the settings there, such as `EXTRA_ROUTES`, goes in again.

## Set up the servers

Build the programs for the servers’ processor. The NATS server is the version in [go.mod](../../go.mod).

```sh
DISTRIBUTION=distributions/webapps.sh GOOS=linux GOARCH=amd64 installers/build.sh program
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o dist/nats-server github.com/nats-io/nats-server/v2
```

The first prints where the distribution’s program is. On a server it is `webapps-shell`, whatever the distribution
calls it. Copy to each server the programs, services and folders it is to have, and `deploy/renew-edge.sh` to one with a
gateway. There, as root:

```sh
role() { # a folder, and the account its service runs as
  useradd --system --user-group --no-create-home --shell /usr/sbin/nologin "$2"
  install -d -g "$2" -m 0750 "/etc/webapps/$1"
  install -g "$2" -m 0640 "$1"/* "/etc/webapps/$1/"
}
install -d -m 0755 /etc/webapps
install -m 0644 ./*.service /etc/systemd/system/
install -m 0755 webapps-shell /usr/local/bin/

# The hub's server:
install -m 0755 nats-server /usr/local/bin/
role nats webapps-nats
role enroll-service webapps-enroll

# The gateway's server:
apt-get install haproxy socat
install -m 0600 haproxy/* /etc/haproxy/
role control-gateway webapps-control
role gateway webapps-gw # without -wrap
install -m 0755 renew-edge.sh /usr/local/sbin/
```

Then delete what you copied.

## Get the gateways’ certificates

A gateway reads `edge-bundle.pem` in its folder. [renew-edge.sh](../../deploy/renew-edge.sh) puts it there each time
certbot has a new certificate, and knows the gateway by the certificate’s name, `webapps-control` or `webapps-data`. On
the gateway’s server, as root, with certbot and openssl:

```sh
certbot register
certbot show_account # the account's address, which the CAA records need first

certbot certonly --cert-name webapps-control --deploy-hook /usr/local/sbin/renew-edge.sh \
  --dns-PROVIDER -d '*.c.infra.example'

# Without -wrap:
certbot certonly --cert-name webapps-data --deploy-hook /usr/local/sbin/renew-edge.sh \
  --dns-PROVIDER -d pair.infra.example
```

`--dns-PROVIDER` is certbot’s plugin for the service that has your DNS. With it, certbot renews by itself. Without one,
give `--manual --preferred-challenges dns` in its place, and run the same command again before the certificate runs out.

## Start

```sh
systemctl daemon-reload

# The hub's server:
systemctl enable --now nats-server webapps-enroll-service

# The gateway's server:
systemctl enable --now webapps-control-gateway
systemctl enable --now webapps-gateway # without -wrap
systemctl restart haproxy # it has run since it was installed
```

On the hub’s server, `curl -s http://127.0.0.1:8222/connz` then lists `enroll`, `control-gateway` and, without `-wrap`,
`gateway`.

With `-wrap`, build the page host from the same source as the programs people get, and start it before they get them:

```sh
DISTRIBUTION=distributions/webapps.sh GATEWAY=c.infra.example deploy/pages/build.sh
```

Deploy only the folder it prints. It serves HTTP on port 8080, for `*.p.example`, behind whatever ends TLS. Keep the
`sw-*.js` beside that folder, and give each one you have kept to the next build, since programs and devices of earlier
versions use them. Run the page host somewhere else than the control gateway, which can’t read what devices send, and
guard it well: a device runs what the page host serves each time it opens its home, so whoever changes that can act as
the device.

To try the hub, run a program built with the same `DISTRIBUTION`, open `open.html` in its data folder, and turn on
**Hub** under **Settings → Other devices**:

```sh
webapps-shell serve -data hub-try -addr 127.0.0.1:4721 -enroll hub/installer/enroll.json
```

## Keep a computer out

HAProxy knows each computer by its name at the hub. On the gateway’s server, this lists those that are connected or were
in the last ten minutes, and how much each sends in a second:

```sh
echo "show table computers" | socat stdio /run/haproxy/admin.sock
echo "show table uploads" | socat stdio /run/haproxy/admin.sock
```

Write the name on a line of its own in `/etc/haproxy/blocked`, and run `systemctl restart haproxy`. That closes every
connection, and all other computers come back by themselves. It refuses the computer’s certificate, not its credentials
at the NATS server, so it stops an ordinary installation and not someone who changes what it connects with. Whoever has
the computer can also join again, as another one without devices. The name `joining` in the list keeps new
computers out in the same way, until you take it away and restart HAProxy again. The limits are in `/etc/haproxy/haproxy.cfg`.

## Renew what runs out

| Certificate | Lasts | Renewed |
| --- | --- | --- |
| `edge-bundle.pem` of each gateway | as long as its CA says, such as 90 days | by certbot. The gateway reads it within a minute |
| `nats/hub.pem` and `haproxy/hub.pem` | 364 days | with the tool, as below. Without them no computer and no gateway reaches the hub |
| `offline/hub-ca.pem`, `enroll-service/computers-ca.pem` and what they signed | 10 years | never. Every computer knows the hub by them, so make another hub before then, and installers for it |
| `control-gateway/client.pem`, with `-wrap` | as long as the CA | never. Every installer has its key’s fingerprint, so another key cuts off every computer that has joined |

When the hub’s certificates have a month left, renew them where you made the keys. The keys and the names stay.

```sh
./hub-keys -renew hub
```

Copy `hub/nats/hub.pem` alone to the hub’s server and `hub/haproxy/hub.pem` alone to the gateway’s, and there, as root:

```sh
# The hub's server:
install -g webapps-nats -m 0640 hub.pem /etc/webapps/nats/
systemctl kill -s HUP nats-server

# The gateway's server:
install -m 0600 hub.pem /etc/haproxy/
systemctl reload haproxy
```

The NATS server closes no connection for it. HAProxy closes those it has within an hour, and the computers connect again
by themselves. On either server, this says when each certificate ends:

```sh
for f in /etc/webapps/*/*.pem /etc/haproxy/*.pem; do
  echo "$f"; openssl x509 -noout -enddate -in "$f" 2>/dev/null || echo "a key"
done
```

## Keep the logs short

The services log no addresses of who connects. HAProxy keeps an address in memory for ten minutes after its last
connection, to count them. Set `MaxRetentionSec` and `MaxFileSec` in `journald.conf`, so that what else
the server logs, such as sign-ins to the server itself, is deleted after some days.

## Serve a public home

A copy of the program on a server can serve a page anyone may open, with the distribution’s installers and web apps to
add. It takes a hub without `-wrap`, which can be one of its own. `apps.example` stands for its name.

1. Start the program there with `serve -enroll`, as above, and turn on **Hub** in its settings. It gets a name,
   credentials and a certificate of its own. Without a screen, reach its address through an SSH tunnel with the same
   port number, and open a copy of its `open.html` on your own computer. Then stop it.
2. Join again, with the name of the home. `HUB` and `DOOR` are `hub` and `door` in `enroll.json`, and `DATA` the
   program’s data folder.

   ```sh
   webapps-shell remote join -data DATA -hub HUB -creds DATA/remote/host.creds -ca DATA/remote/hub-ca.pem \
     -door DOOR -door-cert DATA/remote/host.pem -home apps.example
   ```

   It prints the computer’s name at the hub.
3. On the gateway’s server, set `EXTRA_ROUTES="-edge apps.example=COMPUTER"` in `/etc/webapps/gateway/settings`, with
   that name for `COMPUTER`. Get the `webapps-data` certificate again with `-d apps.example` added, and restart
   `webapps-gateway`.
4. Lead `apps.example` to the gateway’s server, and start the program again.

`-public NAME=APP` in step 2 also shares an app’s own files with anyone, by a name that needs the same in steps 3 and 4.
As from any computer, HAProxy takes at most 10 MB a second from the home, for everyone who downloads there together.

What the home offers is in `remote` in the program’s data folder:

- `downloads` has the files, and `installers.json` lists them. [Making a release](../making-a-release/README.md) says how. Keep
  private downloads out of both.
- To offer web apps, put each package in `downloads` as `<id>.webapp`, then list it with its SHA-256 in `webapps.json`.
  Its `package` is `/<id>.webapp`.
- To publish a privacy policy at `/privacy` and terms at `/terms`, put them in `privacy.html` and `terms.html`, each as
  one page without scripts.
