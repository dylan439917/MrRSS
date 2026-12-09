package feed

import (
	"strconv"
	"strings"

	"github.com/mmcdole/gofeed"
)

// maxMediaDurationSeconds bounds accepted durations; anything longer is
// treated as malformed (for example a byte count in the wrong attribute).
const maxMediaDurationSeconds = 7 * 24 * 60 * 60

// extractMediaDuration returns the length of an item's audio or video in
// seconds, or 0 when the feed does not state it. It reads itunes:duration
// (podcasts) and the duration attribute of media:content, directly or inside
// media:group (Media RSS).
func extractMediaDuration(item *gofeed.Item) int {
	if item == nil {
		return 0
	}
	if item.ITunesExt != nil {
		if seconds := parseMediaDuration(item.ITunesExt.Duration); seconds > 0 {
			return seconds
		}
	}
	mediaExt, ok := item.Extensions["media"]
	if !ok {
		return 0
	}
	for _, content := range mediaExt["content"] {
		if seconds := parseMediaDuration(content.Attrs["duration"]); seconds > 0 {
			return seconds
		}
	}
	for _, group := range mediaExt["group"] {
		for _, content := range group.Children["content"] {
			if seconds := parseMediaDuration(content.Attrs["duration"]); seconds > 0 {
				return seconds
			}
		}
	}
	return 0
}

// parseMediaDuration parses "HH:MM:SS", "MM:SS" or a number of seconds
// (fractions are truncated). Invalid or out-of-range values yield 0.
func parseMediaDuration(value string) int {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	parts := strings.Split(value, ":")
	if len(parts) > 3 {
		return 0
	}
	total := 0.0
	for i, part := range parts {
		n, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
		if err != nil || n < 0 {
			return 0
		}
		// Minutes and seconds after the first field must be below 60.
		if i > 0 && n >= 60 {
			return 0
		}
		total = total*60 + n
	}
	seconds := int(total)
	if seconds <= 0 || seconds > maxMediaDurationSeconds {
		return 0
	}
	return seconds
}
