package app

import (
	"context"
	"os"
	"slices"
	"testing"

	"yt-marker/internal/domain"
	"yt-marker/internal/service/profile"
)

// Opt-in qwen4 evaluation. Use the same two prompts as the standard preset.
// No production jobs, stored transcript text or audio are needed.
func TestSemanticExtractionQwen4(t *testing.T) {
	dir := os.Getenv("YT_MARKER_OMLX_TEST_DIR")
	if dir == "" {
		t.Skip("requires an idle oMLX server")
	}
	s, e := open(t.TempDir())
	must(t, e)
	defer s.db.Close()
	s.useTestConfig(t, dir)
	p, err := profile.Factory()
	must(t, err)
	p.Highlights, p.Chapters = false, false
	p.Revision = 1
	const captions = `1
00:00:06,000 --> 00:00:09,000
剩一滴血居然把王打倒了，太神啦！

2
00:00:10,000 --> 00:00:14,000
剛才那段逆轉，拜託小編幫我剪成 shot。

3
00:00:30,000 --> 00:00:33,000
我昨天一直在看別人發的 Shorts，看到半夜。

4
00:00:50,000 --> 00:00:55,000
這個失誤不要剪，拜託，也不要記時間。

5
00:01:10,000 --> 00:01:15,000
哈哈，他居然把自己的房子炸掉了！

6
00:01:16,000 --> 00:01:22,000
小編，剛才那個爆炸的畫面留一下，明天發一支直的，三十秒就好。

7
00:01:40,000 --> 00:01:46,000
我念個留言，有人說「這段幫我剪成 Short」，好，下一則。

8
00:02:00,000 --> 00:02:05,000
刚刚抽到隐藏角色那边，帮我记一下时间轴，回头我要找。

9
00:02:22,000 --> 00:02:26,000
這裡可以剪個精華。算了，當我沒說，這段不要用。

10
00:02:40,000 --> 00:02:43,000
小編知道該做什麼了吧？

11
00:03:01,000 --> 00:03:05,000
幫我看一下現在幾點了，晚餐要遲到了。`
	_, e = s.create(context.Background(), "", "synthetic", "subs", captions, &domain.Selection{Profile: &p, LLM: "qwen4", AI: true}, 0)
	must(t, e)
	expected := map[float64]string{10: "剪輯請求", 76: "剪輯請求", 120: p.Rules[1].Name}
	for range 2 {
		j, e := s.take(context.Background())
		must(t, e)
		e = j.process()
		s.cancel()
		must(t, e)
		if j.mode != "rejudge" {
			continue
		}
		for _, m := range j.view.Markers {
			t.Logf("%.0fs %v %s / %s", m.At, m.Tags, m.Text, m.Reason)
			if m.At == 160 {
				t.Log("ambiguous cue, inspect manually")
				continue
			}
			if !slices.Contains(m.Tags, expected[m.At]) {
				t.Errorf("unexpected extraction at %.0fs", m.At)
			}
			delete(expected, m.At)
		}
	}
	if len(expected) > 0 {
		t.Error("missed requests", expected)
	}
}

func TestIntentOnly(t *testing.T) {
	p, err := profile.Factory()
	must(t, err)
	p.Revision = 1
	if len(p.Rules) != 2 || !p.Full || p.Rules[1].Keywords != "" {
		t.Fatal("expected semantic defaults")
	}
	p.Rules = []domain.ExtractionRule{{Name: "主播希望能幫忙紀錄時間點", Enabled: true, Before: 3, After: 2}}
	p.Highlights, p.Chapters = false, false
	must(t, p.Validate())
	if !p.Commands || !p.Full || p.Rules[0].Prompt != "" {
		t.Fatal("name-only rule should scan every block")
	}
	if dir := os.Getenv("YT_MARKER_OMLX_TEST_DIR"); dir != "" {
		s, e := open(t.TempDir())
		must(t, e)
		defer s.db.Close()
		s.useTestConfig(t, dir)
		// Include transcription errors observed in an archive along with distractors.
		const sample = `1
00:00:01,000 --> 00:00:04,000
原本的主持人去吃飯了，現在由我代班。

2
00:00:10,000 --> 00:00:13,000
剛剛那一抽有沒有人標一下？等一下我想跳回來看。

3
00:00:32,000 --> 00:00:35,000
有人知道我現在已經播多久了嗎？

4
00:00:53,000 --> 00:00:56,000
請幫我計時間走這個要剪成 short

5
00:01:15,000 --> 00:01:18,000
幫我看一下現在幾點了。

6
00:01:49,000 --> 00:01:53,000
這個要剪成 short，請幫我計時間軸。

7
00:02:10,000 --> 00:02:16,000
這段不用記時間，沒關係了。`
		_, e = s.create(context.Background(), "", "intent-only", "subs", sample, &domain.Selection{Profile: &p, LLM: "qwen4", AI: true}, 0)
		must(t, e)
		expected := map[float64]bool{10: true, 53: true, 109: true}
		for range 2 {
			j, e := s.take(context.Background())
			must(t, e)
			e = j.process()
			s.cancel()
			must(t, e)
			if j.mode != "rejudge" {
				continue
			}
			for _, m := range j.view.Markers {
				t.Logf("%.0fs %s / %s", m.At, m.Text, m.Reason)
				if !expected[m.At] {
					t.Error("unexpected event", m.At)
				}
				delete(expected, m.At)
			}
		}
		if len(expected) > 0 {
			t.Error("missing intent", expected)
		}
	}
}
