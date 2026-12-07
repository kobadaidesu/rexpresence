// Package presence describes the public activity exchanged between Rex and Discord.
package presence

// Activity is immutable after publication. A nil *Activity means clear the presence.
type Activity struct {
	SessionID string `json:"-"`
	Details   string
	Group     string
	Project   string
	Custom    bool  // Use only the explicit details, never automatic templates.
	Card      *Card // Immutable snapshot. Nil uses the default appearance.
	Started   int64 // Unix timestamp in seconds.
	// Image overrides the card's logo when set, such as with a program's own logo.
	Image string
	// Badge is a small image shown over the corner of the logo, with BadgeText on hover.
	Badge, BadgeText string
}
