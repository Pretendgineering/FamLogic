package main

import "time"

// inAdminMode puts a person's phone in Admin Mode, as their password would (TestAdminModePassword
// checks that part).
func (e *testEnv) inAdminMode(token, member string) {
	e.app.adminModes.start("phone:"+hashToken(token), member, time.Now().Add(adminModeTime))
}
