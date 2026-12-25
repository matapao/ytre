package shell

// Enrolling: a shell joins as the person turns its hub switch on. A change
// of hub identity requires confirmation. It makes a key of its own, asks
// the hub's enrollment service (EnrollmentSigner, which the hub's owner runs) with
// public credentials that may ask that and nothing else, and is given its
// credentials: a random name of its own, which may take only the streams to
// that name. The seed of its key never leaves this computer. Nothing about
// the shell or the person is sent or kept: the key's public half alone.

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	_ "embed"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/matapao/indre/transport"
	"github.com/matapao/ytre/internal/hubconfig"
	"github.com/matapao/ytre/internal/identity"
	"github.com/nats-io/jwt/v2"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nkeys"
)

// Empty in ordinary builds. The installer overlays only the validated public enrollment file.
//
//go:embed enroll.empty
var installerEnrollment []byte

// EnrollConf is where a shell enrolls: the hub, the domain its random names
// are under, the public credentials that may ask to enroll, and the hub's own
// CA when it has one (PEM).
type EnrollConf struct {
	Hub   string `json:"hub"`
	Zone  string `json:"zone"`
	Creds string `json:"creds"`
	CA    string `json:"ca,omitempty"`
	// Own: the zone's names are sealed, each ending its TLS at the shell with
	// a root of the shell's own; Pair: the gateway's pairing page.
	Own  bool   `json:"own,omitempty"`
	Pair string `json:"pair,omitempty"`
	// ConnZone: where the AI chats' connector is named, when not the
	// default (RemoteConf.connectorZone).
	ConnZone string `json:"connZone,omitempty"`
	// Control: the connector on the hub's control channel (RemoteConf.Control).
	Control bool `json:"control,omitempty"`
	// Wrap routes paired pages and MCP through one gateway-authenticated listener.
	Wrap       string `json:"wrap,omitempty"`
	GatewayPin string `json:"gatewayPin,omitempty"`
	// HostSigner pins the service's dedicated signing key for new hosts.
	HostSigner string `json:"hostSigner,omitempty"`
	// Door is where computers go in to the hub, when that isn't Hub, which is
	// still what the hub is known by (hubdoor.go). Cert is the certificate for
	// joining there, for the key in Creds (PEM).
	Door string `json:"door,omitempty"`
	Cert string `json:"cert,omitempty"`
}

// ReadEnroll reads an EnrollConf from its file.
func ReadEnroll(file string) (*EnrollConf, error) {
	b, err := os.ReadFile(file) //nolint:gosec // the file the shell's owner names
	if err != nil {
		return nil, err
	}
	return decodeEnroll(file, b)
}

func (s *shell) loadEnrollment(file string, bundled []byte) error {
	var err error
	switch {
	case file != "":
		s.enroll, err = ReadEnroll(file)
	case len(bundled) != 0:
		s.enroll, err = decodeEnroll("installer enrollment", bundled)
	}
	// Before any listener starts, leave the old identity dormant. Keep its
	// credentials and grants until the owner confirms and enrollment succeeds.
	if rm := s.remote; err == nil && rm != nil && rm.joined && s.enroll.replaces(rm.conf) {
		rm.joined, rm.reconnect = false, randID()
	}
	return err
}

func (ec *EnrollConf) replaces(c RemoteConf) bool {
	// Never take over a public host or an unrelated self-hosted setup.
	if ec == nil || ec.Wrap == "" || c.Home != "" || len(c.Public) != 0 {
		return false
	}
	sameZone := c.Control && strings.EqualFold(c.ConnZone, ec.ConnZone)
	if c.Hub != ec.Hub {
		return sameZone
	}
	return !sameZone || c.HostSigner != ec.HostSigner || c.Wrap != ec.Wrap || c.GatewayPin != ec.GatewayPin
}

func decodeEnroll(file string, b []byte) (*EnrollConf, error) {
	var ec EnrollConf
	if err := json.Unmarshal(b, &ec); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	if err := ec.check(); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return &ec, nil
}

func (ec *EnrollConf) check() error {
	if ec.Hub == "" || ec.Creds == "" {
		return errors.New("needs hub and creds")
	}
	if err := transport.CheckHub(ec.Hub); err != nil {
		return err
	}
	if (ec.Wrap != "" || ec.HostSigner != "") && !nkeys.IsValidPublicAccountKey(ec.HostSigner) {
		return errors.New("hostSigner must be a public account key")
	}
	if ec.Door != "" || ec.Cert != "" {
		if err := checkDoor(ec.Door); err != nil {
			return err
		}
		if _, err := doorPair([]byte(ec.Creds), []byte(ec.Cert)); err != nil {
			return err
		}
	}
	ec.Zone = strings.ToLower(ec.Zone)
	return ec.remoteConf().checkChannel()
}

func (ec *EnrollConf) remoteConf() RemoteConf {
	return RemoteConf{Hub: ec.Hub, Zone: ec.Zone, Own: ec.Own, Pair: ec.Pair, ConnZone: ec.ConnZone,
		Control: ec.Control, Wrap: ec.Wrap, GatewayPin: ec.GatewayPin, HostSigner: ec.HostSigner, Door: ec.Door}
}

var errNoEnroll = errors.New("this shell has no hub to join: " + identity.This.Program + " remote join")

// hubTLS is the hub's own CA alone, when there is one.
func hubTLS(ca []byte) (nats.Option, error) {
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(ca) {
		return nil, errors.New("the hub's CA: no PEM certificate")
	}
	return nats.Secure(&tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}), nil
}

func (ec *EnrollConf) credentials() (string, []byte, error) {
	tok, err := jwt.ParseDecoratedJWT([]byte(ec.Creds))
	if err != nil {
		return "", nil, errors.New("invalid enrollment credentials")
	}
	kp, err := jwt.ParseDecoratedUserNKey([]byte(ec.Creds))
	if err != nil {
		return "", nil, errors.New("invalid enrollment key")
	}
	defer kp.Wipe()
	pubSeed, err := kp.Seed()
	if err != nil {
		return "", nil, errors.New("missing enrollment key")
	}
	return tok, pubSeed, nil
}

func enrollmentClaims(token, role string) *jwt.UserClaims {
	uc, err := jwt.DecodeUserClaims(token)
	if err != nil || uc.BearerToken {
		return nil
	}
	validation := jwt.CreateValidationResults()
	uc.Validate(validation)
	want, err := hubconfig.Permissions(role)
	if err != nil || validation.IsBlocking(true) || !reflect.DeepEqual(uc.Permissions, want) {
		return nil
	}
	return uc
}

// InstallerEnrollment releases only a public enrollment user's credentials.
// Never copy an unchecked file, comments, extra seeds or private PEM blocks.
func InstallerEnrollment(b []byte) ([]byte, error) {
	invalid := errors.New("expected an enrollment-only public user and public hub settings")
	var ec EnrollConf
	if jsonv2.Unmarshal(b, &ec, jsonv2.RejectUnknownMembers(true)) != nil || ec.check() != nil {
		return nil, invalid
	}
	for _, name := range []string{ec.Zone, ec.Pair, ec.ConnZone} {
		if name != "" && !transport.ValidName(strings.ToLower(name)) {
			return nil, invalid
		}
	}
	if ec.CA != "" {
		block, rest := pem.Decode([]byte(ec.CA))
		if block == nil || block.Type != "CERTIFICATE" || len(block.Headers) != 0 || len(rest) != 0 {
			return nil, invalid
		}
		if cert, err := x509.ParseCertificate(block.Bytes); err != nil || !cert.IsCA {
			return nil, invalid
		}
		ec.CA = string(pem.EncodeToMemory(block))
	}
	tok, seed, err := ec.credentials()
	if err != nil {
		return nil, invalid
	}
	defer clear(seed)
	if enrollmentClaims(tok, hubconfig.EnrollmentFor(ec.Wrap != "").Public) == nil {
		return nil, invalid
	}
	creds, err := jwt.FormatUserConfig(tok, seed)
	if err != nil || string(creds) != ec.Creds {
		return nil, invalid
	}
	if ec.Cert != "" {
		pair, err := doorPair(creds, []byte(ec.Cert))
		if err != nil || pair.Leaf.IsCA || pair.Leaf.Subject.CommonName != Joining ||
			!slices.Equal(pair.Leaf.ExtKeyUsage, []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}) {
			return nil, invalid
		}
		ec.Cert = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: pair.Leaf.Raw}))
	}
	return json.Marshal(ec)
}

// connect goes to the hub as the user of creds, at its door with cert.
func (ec *EnrollConf) connect(creds, cert []byte, opts ...nats.Option) (*nats.Conn, error) {
	opts = append(opts, nats.Name("ytre"), nats.UserCredentialBytes(creds))
	if ec.CA != "" {
		o, err := hubTLS([]byte(ec.CA))
		if err != nil {
			return nil, err
		}
		opts = append(opts, o)
	}
	if ec.Door == "" {
		return transport.ConnectHub(ec.Hub, opts...)
	}
	return transport.ConnectHub(ec.Door, append(opts, showing(func() (tls.Certificate, error) { return doorPair(creds, cert) })...)...)
}

// enrolled is what the enrollment service answers: credentials for a new host,
// at a hub with a door its certificate there too, or why it gives none.
type enrolled struct {
	JWT   string `json:"jwt,omitempty"`
	Cert  string `json:"cert,omitempty"`
	Error string `json:"error,omitempty"`
}

// ask puts a question to the hub's enrollment service, as anyone who joins may.
func (ec *EnrollConf) ask(ctx context.Context, connecting time.Duration, question map[string]string) (enrolled, error) {
	var got enrolled
	route := hubconfig.EnrollmentFor(ec.Wrap != "")
	nc, err := ec.connect([]byte(ec.Creds), []byte(ec.Cert), nats.Timeout(connecting), nats.CustomInboxPrefix(route.Inbox()))
	if err != nil {
		return got, fmt.Errorf("the hub: %w", err)
	}
	defer nc.Close()
	b, _ := json.Marshal(question)
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	msg, err := nc.RequestWithContext(ctx, route.Subject, b)
	if err != nil {
		return got, fmt.Errorf("the hub's enrollment: %w", err)
	}
	if json.Unmarshal(msg.Data, &got) != nil || got.Error != "" {
		return got, errors.New("the hub refused enrollment")
	}
	return got, nil
}

// enroll joins the hub ec names, as a new host.
func (rm *remote) enroll(ctx context.Context, ec *EnrollConf) error {
	if ec == nil {
		return errNoEnroll
	}
	tok, pubSeed, err := ec.credentials()
	if err != nil {
		return err
	}
	clear(pubSeed)
	channelUser := enrollmentClaims(tok, hubconfig.EnrollmentFor(true).Public)
	if (channelUser != nil) != (ec.Wrap != "") {
		return errors.New("public credential does not match the enrollment route")
	}
	user, err := nkeys.CreateUser()
	if err != nil {
		return err
	}
	defer user.Wipe()
	pub, err := user.PublicKey()
	if err != nil {
		return errors.New("cannot create enrollment key")
	}
	seed, err := user.Seed()
	if err != nil {
		return errors.New("cannot create enrollment seed")
	}
	defer clear(seed)
	const connecting = 15 * time.Second
	got, err := ec.ask(ctx, connecting, map[string]string{"key": pub})
	if err != nil {
		return err
	}
	creds, err := jwt.FormatUserConfig(got.JWT, seed)
	if err != nil {
		return errors.New("the hub returned invalid credentials")
	}
	defer clear(creds)
	var ca, cert []byte
	if ec.CA != "" {
		ca = []byte(ec.CA)
	}
	if ec.Door != "" {
		cert = []byte(got.Cert)
	}
	if rm.reconnect != "" {
		// Prove the broker accepts the new host before replacing a saved
		// identity. The normal relay connection can retry in the background.
		probe, err := ec.connect(creds, cert, nats.Timeout(connecting), nats.NoReconnect())
		if err != nil {
			return errors.New("the hub refused the new host")
		}
		probe.Close()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	rm.mu.Lock()
	defer rm.mu.Unlock()
	// Ensure the profile can persist access changes before committing the
	// new credentials. After that point the changed GrantID also protects
	// a crash between publication of remote.json and the next state save.
	if rm.reconnect != "" {
		if err := rm.saveLocked(); err != nil {
			return err
		}
	}
	conf, err := joinWith(rm.s.data, ec.remoteConf(), creds, ca, cert)
	if err != nil {
		return err
	}
	if rm.reconnect != "" {
		// The old relay never ran in this process, so there are no live
		// remote requests or OAuth sessions. Direct devices keep their views.
		for id, d := range rm.devices {
			if !d.Direct {
				rm.cleanup = append(rm.cleanup, id)
				delete(rm.devices, id)
			}
		}
		clear(rm.assistants)
		clear(rm.clients)
		clear(rm.names)
		clear(rm.salts)
		rm.conn, rm.connPin, rm.code, rm.reconnect = "", nil, pairCode{}, ""
	}
	rm.confMu.Lock()
	rm.conf, rm.joined = conf, true
	rm.confMu.Unlock()
	rm.changedLocked()
	return nil
}

// hostLetters are a host's name's: ValidHost's.
const hostLetters = "abcdefghijklmnopqrstuvwxyz0123456789"

// newHost is a random host name: 20 of hostLetters (about 103 bits).
func newHost() string {
	b := make([]byte, 20)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = hostLetters[int(b[i])%len(hostLetters)]
	}
	return string(b)
}

// hostClaims are a new host's: its name, and the streams to it alone.
func hostClaims(key, host string) *jwt.UserClaims {
	uc := jwt.NewUserClaims(key)
	uc.Name = host
	uc.Permissions = hostPermissions(host)
	return uc
}

func hostPermissions(host string) jwt.Permissions {
	dataOpen, dataUp, dataDown := transport.DataSubjects(host)
	p := channelPermissions(host)
	p.Sub.Allow.Add(dataOpen, dataUp)
	p.Pub.Allow.Add(dataDown)
	return p
}

func channelPermissions(host string) jwt.Permissions {
	open, up, down := transport.ControlSubjects(host)
	var p jwt.Permissions
	p.Sub.Allow.Add(open, up)
	p.Pub.Allow.Add(down)
	p.Resp = &jwt.ResponsePermission{MaxMsgs: 1} // its answer to each open
	return p
}

// HostSignerScope is the account's policy for a dedicated enrollment key.
// The service chooses the name. The template itself cannot guarantee uniqueness.
func HostSignerScope(key string) *jwt.UserScope {
	return signerScope(key, "webapps-host", hostPermissions("{{name()}}"))
}

const channelRole = "webapps-channel"

// ChannelSignerScope limits a wrapped host to its single stream family.
func ChannelSignerScope(key string) *jwt.UserScope {
	return signerScope(key, channelRole, channelPermissions("{{name()}}"))
}

func signerScope(key, role string, permissions jwt.Permissions) *jwt.UserScope {
	s := jwt.NewUserScope()
	s.Key, s.Role = key, role
	s.Template.Permissions = permissions
	s.Template.AllowedConnectionTypes.Add(jwt.ConnectionTypeStandard)
	return s
}

// EnrollmentSigner binds a signing decision to the key and account we checked.
type EnrollmentSigner struct {
	key     nkeys.KeyPair
	account string
	scoped  bool
	wrapped bool
	expires int64
	// computers signs a certificate for each computer, at a hub with a door.
	computers tls.Certificate
}

// Certify has s give each computer a certificate for the hub's door too, signed
// by the CA in these two files (PEM).
func (s *EnrollmentSigner) Certify(certFile, keyFile string) error {
	ca, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return err
	}
	if !ca.Leaf.IsCA {
		return errors.New("the certificate for signing computers' is no CA's")
	}
	s.computers = ca
	return nil
}

// NewEnrollmentSigner uses explicit permissions unless both trusted local JWT
// files are supplied. A bare user signed by an ordinary key can be unrestricted.
func NewEnrollmentSigner(key nkeys.KeyPair, account, operatorFile, accountFile string) (*EnrollmentSigner, error) {
	s := &EnrollmentSigner{key: key, account: account}
	if operatorFile == "" && accountFile == "" {
		return s, nil
	}
	pub, err := key.PublicKey()
	if operatorFile == "" || accountFile == "" || err != nil || !nkeys.IsValidPublicAccountKey(account) || account == pub {
		return nil, errors.New("scoped enrollment requires both JWTs, the account and a separate signing key")
	}
	data, err := readStored(operatorFile, 1<<20)
	if err != nil {
		return nil, err
	}
	op, err := jwt.DecodeOperatorClaims(strings.TrimSpace(string(data)))
	if err != nil || op.Issuer != op.Subject {
		return nil, errors.New("invalid enrollment operator JWT")
	}
	data, err = readStored(accountFile, 1<<20)
	if err != nil {
		return nil, err
	}
	claim, err := jwt.DecodeWithResolver(strings.TrimSpace(string(data)), op.ResolveKey)
	ac, ok := claim.(*jwt.AccountClaims)
	if err != nil || !ok || ac.Subject != account || !op.DidSign(ac) {
		return nil, errors.New("the operator did not sign this enrollment account")
	}
	results := jwt.CreateValidationResults()
	op.Validate(results)
	ac.Validate(results)
	scope, ok := ac.SigningKeys[pub].(*jwt.UserScope)
	if results.IsBlocking(true) || !ok || ac.PrincipalID() == pub || !matchesHostScope(scope, pub) {
		return nil, errors.New("the enrollment account needs a valid scoped host signer")
	}
	s.scoped = true
	s.wrapped = scope.Role == channelRole
	s.expires = ac.Expires
	if op.Expires != 0 && (s.expires == 0 || op.Expires < s.expires) {
		s.expires = op.Expires
	}
	return s, nil
}

func matchesHostScope(scope *jwt.UserScope, pub string) bool {
	want := HostSignerScope(pub)
	if scope.Role == channelRole {
		want = ChannelSignerScope(pub)
	}
	for _, s := range []*jwt.UserScope{scope, want} {
		slices.Sort(s.Template.Sub.Allow)
		slices.Sort(s.Template.Pub.Allow)
	}
	return scope.Key == pub && scope.Role == want.Role && reflect.DeepEqual(scope.Template, want.Template)
}

// Require the dedicated service user for a channel signer. Keep legacy
// deployments that authenticate without a user JWT on their existing queue.
func (s *EnrollmentSigner) matchesService(nc *nats.Conn) bool {
	if nc.Opts.UserJWT == nil {
		return !s.wrapped
	}
	tok, err := nc.Opts.UserJWT()
	if err != nil {
		return false
	}
	uc := enrollmentClaims(tok, hubconfig.EnrollmentFor(true).Service)
	if uc == nil {
		return !s.wrapped
	}
	return s.wrapped && cmp.Or(uc.IssuerAccount, uc.Issuer) == s.account
}

// Serve is the hub's enrollment service. Each ask with a user's public key is
// answered with credentials for a new host, signed by s. The host's name is
// made here, never taken from a request or a user tag. It keeps and logs
// nothing of an ask. It serves until ctx ends, or the hub ends it.
func (s *EnrollmentSigner) Serve(ctx context.Context, nc *nats.Conn) error {
	// The verified account template chooses the queue, so credentials for
	// another one must not get as far as subscribing.
	if !s.matchesService(nc) {
		return errors.New("enrollment service credentials do not match the signer policy")
	}
	route := hubconfig.EnrollmentFor(s.wrapped)
	sub, err := nc.QueueSubscribeSync(route.Subject, route.Queue)
	if err != nil {
		return err
	}
	defer context.AfterFunc(ctx, func() { _ = sub.Unsubscribe() })()
	for {
		m, err := sub.NextMsg(time.Hour) // NextMsgWithContext hears no refusal that comes while it waits
		switch {
		case ctx.Err() != nil:
			return nil
		case err == nil:
			// The asker names where the answer goes, and may listen in one place alone. The service may send to more.
			if strings.HasPrefix(m.Reply, route.Inbox()+".") {
				b, _ := json.Marshal(s.answer(m.Data)) //nolint:gosec // G117: no secret, the key to it stays with whoever asked
				_ = m.Respond(b)
			}
		case errors.Is(err, nats.ErrTimeout):
		case errors.Is(err, nats.ErrSlowConsumer), errors.Is(err, nats.ErrNoResponders):
			// That one lost asks, or was none: a message that looks like the hub's own answer.
		default:
			return err
		}
	}
}

// host is the computer whose credentials token is, if s signed them.
func (s *EnrollmentSigner) host(token string) *jwt.UserClaims {
	uc, err := jwt.DecodeUserClaims(token)
	if err != nil {
		return nil
	}
	results := jwt.CreateValidationResults()
	uc.Validate(results)
	if pub, err := s.key.PublicKey(); err != nil || uc.Issuer != pub || !transport.ValidHost(uc.Name) || results.IsBlocking(true) {
		return nil
	}
	return uc
}

// answer is what an ask gets: a new host's credentials, or why not. A computer
// that joined before the hub had a door shows the credentials it has, and gets
// the certificate for them. Neither is of use without the computer's key, so
// nothing has to prove here who asks.
func (s *EnrollmentSigner) answer(b []byte) enrolled {
	refuse := func(why string) enrolled { return enrolled{Error: why} }
	var ask struct {
		Key string `json:"key"`
		JWT string `json:"jwt"`
	}
	if json.Unmarshal(b, &ask) != nil {
		return refuse("send a user's public key")
	}
	got, name, key := enrolled{}, "", ask.Key
	if ask.JWT != "" {
		uc := s.host(ask.JWT)
		if uc == nil || s.computers.Leaf == nil {
			return refuse("no certificate for these credentials")
		}
		name, key = uc.Name, uc.Subject
	} else {
		if !nkeys.IsValidPublicUserKey(key) {
			return refuse("send a user's public key")
		}
		uc := hostClaims(key, newHost())
		if s.scoped {
			if s.expires != 0 && time.Now().Unix() >= s.expires {
				return refuse("enrollment authority expired")
			}
			uc.SetScoped(true)
			uc.Expires = s.expires
		}
		if pub, _ := s.key.PublicKey(); s.account != "" && s.account != pub {
			uc.IssuerAccount = s.account
		}
		tok, err := uc.Encode(s.key)
		if err != nil {
			return refuse("couldn't sign")
		}
		got.JWT, name = tok, uc.Name
	}
	if s.computers.Leaf != nil {
		cert, err := SignComputer(s.computers, name, key)
		if err != nil {
			return refuse("couldn't sign")
		}
		got.Cert = string(cert)
	}
	return got
}
