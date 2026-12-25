package prompt

import (
	"encoding/json"
	"fmt"

	"yt-marker/internal/domain"
)

const rulePrompt = unitRules + ` 根據以下規則逐一判斷。任何發言者都可能符合，包括代班者與觀眾。身分不明請標註未知，禁止推測身分。每筆需有可核對原句與理由。相同焦點只列一次，tags 可同時列多個符合的規則名稱，必須完全照抄。from <= focus，to >= from。依各規則前後分鐘數限制回看範圍。只回 {"events":[{"tags":["規則名稱"],"title":"標題","summary":"事件經過","reason":"符合理由","from":1,"focus":2,"to":3}]}。規則資料：`

func Rules(rules []domain.ExtractionRule, engine, minutes int) string {
	data, _ := json.Marshal(rules)
	prompt := rulePrompt + string(data)
	if engine >= 3 {
		prompt += "\n請依上下文與實際意圖分類，關鍵字只用於預篩。可辨識同義說法、簡繁混用和語音轉錄誤字（例如 Short 被聽成 shot）。須有足夠原句佐證，不得臆補漏掉的發言。"
	}
	if engine >= 4 {
		prompt += `
每條規則的 name 就是要找的情境或意圖，prompt 只是選填的補充。即使 prompt 空白，也要依 name 判斷。主播指當下主持的人，包含代班者。
逐行判斷：先確認發言的目的，直接請託、委婉暗示或疑問句都可能符合。例：「紀錄時間點」指留下可回找片段的標記，單問鐘點、直播時長或只要求剪片均不符合。否定或撤回只排除所指的那次事件。
逐次列出：offsets 按 lines 順序列出相對秒數，僅用於分辨間隔，輸出仍用行號。每次獨立表達意圖的原句各自作為一筆事件的 focus。即使兩次請託的用詞或目的相同，中間隔了別的話題，也必須各列一筆，禁止在一筆理由裡概括多次請託。摘要說明當時發生的事，理由與摘要不要提行號。`
	}
	if engine >= 6 {
		prompt += timelineStyle + "收錄原因只寫原句如何符合規則，摘要寫當時的情境，兩者不要重複。"
	}
	if minutes > 0 {
		prompt += liveUnitPrompt(minutes)
	}

	return prompt
}

func RetryRules(original string, e error, first, last int) string {
	return original + fmt.Sprintf("\n上次回覆未通過檢查。%s。請完整重列事件，focus 只能用第 %d 到 %d 行。前後文只供參考，沒有符合的事件請回傳 {\"events\":[]}。", e, first, last)
}
