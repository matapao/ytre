package hubconfig

import "testing"

// NATS takes a side without a permission as unrestricted, so a role has both,
// and any other name none at all.
func TestPermissions(t *testing.T) {
	for _, role := range []string{"gateway", "control-gateway", "enroll-public", "enroll-service", "channel-enroll-public", "channel-enroll-service"} {
		p, err := Permissions(role)
		if err != nil || len(p.Sub.Allow) == 0 || len(p.Pub.Allow) == 0 && p.Resp == nil {
			t.Errorf("%s: %+v %v", role, p, err)
		}
	}
	for _, role := range []string{"", "Gateway", "gateway ", "enroll", "channel-gateway"} {
		if p, err := Permissions(role); err == nil {
			t.Errorf("%q has permissions: %+v", role, p)
		}
	}
}
