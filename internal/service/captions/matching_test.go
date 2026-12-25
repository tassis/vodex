package captions

import "testing"

func TestSearchKeys(t *testing.T) {
	for _, pair := range [][2]string{
		{"剪輯精華", "剪辑精华"}, {"幫我記時間軸", "帮我记时间轴"},
		{"觀眾代班", "观众代班"}, {"請剪成　ＳＨＯＲＴｓ！", "请剪成 shorts"},
		{"ＡＢＣ１２３", "abc123"},
	} {
		if MatchKey(pair[0]) == "" || MatchKey(pair[0]) != MatchKey(pair[1]) {
			t.Errorf("not equivalent: %q vs %q", pair[0], pair[1])
		}
	}
	terms := KeywordKeys("剪輯、剪辑，ＳＨＯＲＴＳ\nShorts", MatchKey)
	if len(terms) != 2 {
		t.Fatal(terms)
	}
}
