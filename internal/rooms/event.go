package rooms

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"mime"
	"strconv"
	"strings"
	"time"

	"github.com/matapao/indre/event"
)

// Pages exchange CloudEvents 1.0 in JSON. The rooms inspect these extensions
// and pass the app's own message data through unchanged.
const (
	extTo      = "to"        // where a message goes: all, leader, or a member's number
	extFrom    = "from"      // the member who sent it
	extChannel = "channel"   // 0 to 255, the app's
	extReplyTo = "inreplyto" // the event an answer answers
)

// The types a page sends.
const (
	TypeOpen  = "webapps.room.open"  // open a room: its sizes, code, listing, meta
	TypeJoin  = "webapps.room.join"  // join one: by invite, ticket, code, resume, or open
	TypeSend  = "webapps.room.send"  // a message, to all, the leader or one member
	TypeState = "webapps.room.state" // this member's state, kept while the room lives
	TypeLink  = "webapps.room.link"  // a ticket to join, for a link or a QR
	TypeMeta  = "webapps.room.meta"  // the room's meta, as its list shows it
	TypeList  = "webapps.room.list"  // the app's listed rooms
	TypeClose = "webapps.room.close" // end a room
	TypeLeave = "webapps.room.leave" // leave it
	TypeQR    = "webapps.qr"         // no longer answered: the client draws its own QR codes
	TypeTime  = "webapps.time"       // the rooms' clock, in ms since the epoch, as {time}
)

// The types a page hears.
const (
	TypeOpened  = "webapps.room.opened"
	TypeWelcome = "webapps.room.welcome"
	TypeMessage = "webapps.room.message"
	TypeMembers = "webapps.room.members"
	TypeLeader  = "webapps.room.leader"
	TypeLinked  = "webapps.room.linked"
	TypeRooms   = "webapps.room.rooms"
	TypeClosed  = "webapps.room.closed"
	TypeError   = "webapps.room.error"
	TypeOK      = "webapps.room.ok"
)

// newID is a random id, hex.
func newID(bytes int) string {
	b := make([]byte, bytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// newEvent is one the rooms send: from source, of type, with data as JSON.
func newEvent(source, typ string, data any) event.Event {
	e := event.Event{ID: newID(8), Source: source, Type: typ, Time: time.Now()}
	if data != nil {
		_ = e.SetData(data)
	}
	return e
}

// errNotJSON: what came isn't a CloudEvent in its JSON format at all.
var errNotJSON = event.ErrNotEvent

// readEvent is a page's event: errNotJSON if it is none, another error if it
// is one the rooms can't take.
func readEvent(b []byte) (event.Event, error) {
	e, err := event.Decode(b)
	if err != nil {
		return e, err
	}
	if len(e.ID) > 128 || len(e.Source) > 512 {
		return e, errors.New("id or source too long")
	}
	if !jsonType(e.DataContentType) {
		return e, errors.New("data must be JSON")
	}
	// A destination must never change to another member or to all: one that
	// is null or empty is no destination.
	if e.Type == TypeSend {
		var address struct{ To, Channel json.RawMessage }
		if err := json.Unmarshal(b, &address); err != nil || string(address.To) == "null" || string(address.Channel) == "null" {
			return e, errors.New("invalid recipient")
		}
	}
	if to, ok := e.Text(extTo); ok && to == "" {
		return e, errors.New("invalid recipient")
	}
	if ch, ok := e.Text(extChannel); ok {
		if _, err := strconv.ParseUint(ch, 10, 8); err != nil {
			return e, errors.New("channel is 0 to 255")
		}
	}
	return e, nil
}

// jsonType says whether a datacontenttype, empty for none, is JSON.
func jsonType(t string) bool {
	if t == "" {
		return true
	}
	m, _, err := mime.ParseMediaType(t)
	return err == nil && (m == event.JSON || m == "text/json" || strings.HasSuffix(m, "+json"))
}

// toOf is where an event goes, as text: "" for everyone.
func toOf(e event.Event) string {
	to, _ := e.Text(extTo)
	return to
}

// jsonData is an event's data when it is JSON, nil if it has none.
func jsonData(e event.Event) (json.RawMessage, error) {
	if len(e.DataBase64) > 0 {
		return nil, errors.New("data must be JSON")
	}
	return e.Data, nil
}
