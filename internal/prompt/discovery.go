package prompt

import "vodex/assets/prompts"

var Scan = prompts.Text("scan")

func RetryScan(err error) string {
	return Scan + "\n" + prompts.Fragments.RetryScan + err.Error()
}
