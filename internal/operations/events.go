package operations

import (
	"crypto/rand"
	"encoding/json"
	"time"

	"github.com/matapao/indre/event"
)

// StateChanged is the type of the event a change to an app's state is.
const StateChanged = "webapps.state.changed"

// StateEvent is a change to app's state as the pages that follow it get it:
// a CloudEvent in JSON about subject ("document", or "folders/" and the
// folder's name), with from, the opaque stamp of who made it, when known.
// Pages render from state, whoever acted.
func StateEvent(app, subject, from string, data any) []byte {
	e := event.Event{ID: rand.Text(), Source: "/apps/" + app, Type: StateChanged, Subject: subject, Time: time.Now()}
	if from != "" {
		_ = e.SetExtension("from", from)
	}
	_ = e.SetData(data)
	b, _ := json.Marshal(e)
	return b
}
