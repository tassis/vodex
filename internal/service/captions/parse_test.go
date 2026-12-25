package captions

import (
	"reflect"
	"testing"

	"yt-marker/internal/domain"
)

func TestParse(t *testing.T) {
	srt := "1\r\n00:00:01,000 --> 00:00:03,000\r\n<i>A &amp; B</i>\r\n"
	if got := Parse(srt); !reflect.DeepEqual(got, []domain.Cue{{Start: 1, End: 3, Text: "A & B"}}) {
		t.Fatal(got)
	}
	vtt := "WEBVTT\n\n00:02.000 --> 00:04.000 align:start\n第一句\n\n00:04.000 --> 00:05.000\n第一句\n第二句\n\n00:00.000 --> 00:01.000\n開場"
	want := []domain.Cue{{Start: 0, End: 1, Text: "開場"}, {Start: 2, End: 4, Text: "第一句"}, {Start: 4, End: 5, Text: "第二句"}}
	if got := Parse(vtt); !reflect.DeepEqual(got, want) {
		t.Fatal(got)
	}
}
