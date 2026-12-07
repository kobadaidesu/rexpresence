package rex

import (
	"testing"
	"time"
)

func TestPresenceClockKeepsTimeAcrossChanges(t *testing.T) {
	var c presenceClock
	t0 := time.Unix(1_000_000, 0)
	start := c.shown(t0)
	if start != t0.Unix() {
		t.Fatalf("first start = %d, want %d", start, t0.Unix())
	}
	// Switching panes, tabs, or programs keeps showing something.
	if got := c.shown(t0.Add(10 * time.Minute)); got != start {
		t.Fatalf("start moved while shown: %d", got)
	}
	// A brief gap, such as an unresolved session, keeps the timer.
	c.gone(t0.Add(11 * time.Minute))
	c.gone(t0.Add(11*time.Minute + 20*time.Second)) // later gone calls keep the first time
	if got := c.shown(t0.Add(11*time.Minute + 30*time.Second)); got != start {
		t.Fatalf("start reset after a brief gap: %d", got)
	}
	// Quitting Rex for longer starts over.
	c.gone(t0.Add(20 * time.Minute))
	later := t0.Add(20*time.Minute + keepTimerFor)
	if got := c.shown(later); got != later.Unix() {
		t.Fatalf("start after a long gap = %d, want %d", got, later.Unix())
	}
}

func TestHerdrImages(t *testing.T) {
	defer func(old string) { HerdrIcon = old }(HerdrIcon)
	cases := []struct {
		mode         string
		inHerdr      bool
		image, badge string
	}{
		{"badge", true, "", HerdrLogo},
		{"badge", false, "", ""},
		{"logo", true, HerdrLogo, ""},
		{"logo", false, "", ""},
		{"always", true, "", HerdrLogo},
		{"always", false, "", HerdrLogo},
		{"logo-always", true, HerdrLogo, ""},
		{"logo-always", false, HerdrLogo, ""},
		{"off", true, "", ""},
	}
	for _, c := range cases {
		HerdrIcon = c.mode
		image, badge, _ := herdrImages(c.inHerdr)
		if image != c.image || badge != c.badge {
			t.Errorf("%s in herdr=%v: image %q badge %q", c.mode, c.inHerdr, image, badge)
		}
	}
}
