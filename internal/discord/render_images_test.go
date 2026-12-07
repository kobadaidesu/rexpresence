package discord

import (
	"testing"

	"rexpresence/internal/presence"
)

func TestRenderImages(t *testing.T) {
	const logo, herdr = "https://example.com/rex.png", "https://example.com/herdr.png"

	plain := Render(&presence.Activity{Details: "Shell"}, logo)
	if a := plain.Assets; a == nil || a.LargeImage != logo || a.SmallImage != "" || a.SmallText != "" {
		t.Fatalf("plain assets = %+v", plain.Assets)
	}

	badge := Render(&presence.Activity{Details: "Codex in herdr", Badge: herdr, BadgeText: "herdr"}, logo)
	if a := badge.Assets; a == nil || a.LargeImage != logo || a.SmallImage != herdr || a.SmallText != "herdr" {
		t.Fatalf("badge assets = %+v", badge.Assets)
	}

	replaced := Render(&presence.Activity{Details: "Codex in herdr", Image: herdr}, logo)
	if a := replaced.Assets; a == nil || a.LargeImage != herdr || a.SmallImage != "" {
		t.Fatalf("logo assets = %+v", replaced.Assets)
	}
}
