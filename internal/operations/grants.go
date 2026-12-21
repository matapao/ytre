package operations

import "slices"

// The names calls and changes travel by: a call to app's operation op on
// webapps.op.<app>.<op>, and app's changes on webapps.state.<app>. A grant
// names what an identity may do by them.
const (
	opPrefix    = "webapps.op."
	statePrefix = "webapps.state."
)

// Subject is what a call to app's operation op travels by.
func Subject(app, op string) string { return opPrefix + app + "." + op }

// StateSubject is what app's changes travel by.
func StateSubject(app string) string { return statePrefix + app }

// Every is the subject that covers each of app's operations.
func Every(app string) string { return opPrefix + app + ".*" }

// Grant is what an identity may do: the operations it may call and serve,
// each a Subject or Every, and the apps whose changes it may follow, each a
// StateSubject. Nothing else grants an operation.
type Grant struct {
	Call   []string
	Serve  []string
	Follow []string
}

// AppGrant is an app's own page's: it calls and serves the app's operations,
// and follows its changes.
func AppGrant(app string) Grant {
	return Grant{Call: []string{Every(app)}, Serve: []string{Every(app)}, Follow: []string{StateSubject(app)}}
}

// CallGrant may call the operations named, of app, and nothing else.
func CallGrant(app string, ops ...string) Grant {
	g := Grant{}
	for _, op := range ops {
		g.Call = append(g.Call, Subject(app, op))
	}
	return g
}

// MayCall says whether g may call app's operation op.
func (g Grant) MayCall(app, op string) bool { return covers(g.Call, app, op) }

// MayServe says whether g may serve app's operation op.
func (g Grant) MayServe(app, op string) bool { return covers(g.Serve, app, op) }

// MayFollow says whether g may follow app's changes.
func (g Grant) MayFollow(app string) bool { return slices.Contains(g.Follow, StateSubject(app)) }

func covers(subjects []string, app, op string) bool {
	return slices.Contains(subjects, Subject(app, op)) || slices.Contains(subjects, Every(app))
}
