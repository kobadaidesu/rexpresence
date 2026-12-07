package rex

import "time"

// keepTimerFor is how long the presence may be gone, such as while Rex
// restarts or a session is briefly unresolved, before its timer starts over.
const keepTimerFor = time.Minute

// presenceClock keeps one start time for as long as Rex keeps showing
// something, so switching panes, tabs, programs, or projects doesn't reset
// Discord's elapsed time. Only a longer absence, such as quitting Rex, does.
type presenceClock struct {
	since  time.Time // when the current stretch started; zero before the first
	goneAt time.Time // when the presence last disappeared; zero while shown
}

// shown returns the start time to report for a presence shown at now.
func (c *presenceClock) shown(now time.Time) int64 {
	if c.since.IsZero() || (!c.goneAt.IsZero() && now.Sub(c.goneAt) >= keepTimerFor) {
		c.since = now
	}
	c.goneAt = time.Time{}
	return c.since.Unix()
}

// gone records that nothing is shown from now on.
func (c *presenceClock) gone(now time.Time) {
	if c.goneAt.IsZero() {
		c.goneAt = now
	}
}
