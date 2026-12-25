package media

import "testing"

func TestVideoID(t *testing.T) {
	for _, url := range []string{"https://youtu.be/abcdefghijk?t=3", "https://www.youtube.com/watch?v=abcdefghijk", "https://youtube.com/live/abcdefghijk", "https://m.youtube.com/shorts/abcdefghijk"} {
		if got := VideoID(url); got != "abcdefghijk" {
			t.Errorf("%s: %s", url, got)
		}
	}
	for _, url := range []string{"https://other.example/watch?v=abcdefghijk", "file:///abc", "https://youtube.com/live", "https://youtu.be/too-short"} {
		if got := VideoID(url); got != "" {
			t.Errorf("accepted %s", url)
		}
	}
}
