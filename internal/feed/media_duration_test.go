package feed

import (
	"testing"

	"github.com/mmcdole/gofeed"
)

func TestParseMediaDuration(t *testing.T) {
	cases := map[string]int{
		"":           0,
		"90":         90,
		"90.7":       90,
		"01:30":      90,
		"1:02:03":    3723,
		" 00:42:05 ": 2525,
		"0":          0,
		"-5":         0,
		"1:75":       0,
		"1:2:3:4":    0,
		"abc":        0,
		"99999999":   0,
		"167:59:59":  604799,
	}
	for input, want := range cases {
		if got := parseMediaDuration(input); got != want {
			t.Errorf("parseMediaDuration(%q) = %d, want %d", input, got, want)
		}
	}
}

func parseItem(t *testing.T, xml string) *gofeed.Item {
	t.Helper()
	feed, err := gofeed.NewParser().ParseString(xml)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(feed.Items) != 1 {
		t.Fatalf("items = %d, want 1", len(feed.Items))
	}
	return feed.Items[0]
}

func TestExtractMediaDuration(t *testing.T) {
	tests := []struct {
		name string
		item string
		want int
	}{
		{
			name: "itunes duration",
			item: `<item><title>e</title><itunes:duration>00:42:05</itunes:duration></item>`,
			want: 2525,
		},
		{
			name: "media content",
			item: `<item><title>v</title><media:content url="https://e.com/v.mp4" duration="125"/></item>`,
			want: 125,
		},
		{
			name: "media group",
			item: `<item><title>v</title><media:group><media:content url="https://e.com/v.mp4" duration="61"/></media:group></item>`,
			want: 61,
		},
		{
			name: "itunes wins over media",
			item: `<item><title>e</title><itunes:duration>30</itunes:duration><media:content url="x" duration="99"/></item>`,
			want: 30,
		},
		{
			name: "invalid itunes falls back to media",
			item: `<item><title>e</title><itunes:duration>soon</itunes:duration><media:content url="x" duration="99"/></item>`,
			want: 99,
		},
		{
			name: "none",
			item: `<item><title>t</title></item>`,
			want: 0,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			xml := `<?xml version="1.0"?><rss version="2.0" xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd" xmlns:media="http://search.yahoo.com/mrss/"><channel><title>f</title>` + tc.item + `</channel></rss>`
			if got := extractMediaDuration(parseItem(t, xml)); got != tc.want {
				t.Fatalf("extractMediaDuration = %d, want %d", got, tc.want)
			}
		})
	}
	if got := extractMediaDuration(nil); got != 0 {
		t.Fatalf("nil item = %d", got)
	}
}
