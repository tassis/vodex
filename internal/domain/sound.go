package domain

// AudioEvent is a prediction over the original recording, never a quotation.
type AudioEvent struct {
	Kind  string  `json:"kind"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Score float32 `json:"score"`
}

// A nil track denotes captions or a transcript made without detection.
type AudioTrack struct {
	Model  string       `json:"model"`
	Events []AudioEvent `json:"events"`
}
