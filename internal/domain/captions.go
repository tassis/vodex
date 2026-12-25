package domain

// Word records a word-level anchor in seconds from the start of the recording.
type Word struct {
	Word  string
	Start float64
}

// Cue is shared by subtitle imports, ASR, transcript storage and export.
type Cue struct {
	Start, End float64
	Text       string
	Words      []Word
}
