package youtube

import (
	"strings"
	"testing"
)

func TestLiveStreamURL(t *testing.T) {
	m := liveMeta{Formats: []liveFormat{{URL: "https://bad.example/test.m3u8", Protocol: "m3u8_native", Vcodec: "none"}, {URL: "https://manifest.googlevideo.com/live.m3u8", Protocol: "m3u8_native", Height: 144}, {URL: "https://manifest.googlevideo.com/audio.m3u8", Protocol: "m3u8", Vcodec: "none"}}}
	if !strings.HasSuffix(m.streamURL(), "/audio.m3u8") {
		t.Fatal(m.streamURL())
	}
}
