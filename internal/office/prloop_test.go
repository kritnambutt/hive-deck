package office

import "testing"

// A worker whose terminal outlived the last office can report in before its floor's boards are open.
func TestLoopPullsWaitsForTheFloorsBoards(t *testing.T) {
	(&Office{}).loopPulls(&Floor{})
}
