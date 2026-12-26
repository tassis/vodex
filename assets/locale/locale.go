// Package locale contains the embedded Traditional Chinese messages and matching patterns.
package locale

import (
	"embed"
	"encoding/json"
)

//go:embed zh-TW/*.json
var catalog embed.FS

var API struct {
	AnalysisNotFound       string
	ReadAnalysis           string
	BuildHTML              string
	TranscriptNotFound     string
	IncorrectPassword      string
	InvalidID              string
	InvalidSetupData       string
	TaskFailed             string
	TaskNotReady           string
	InvalidSegment         string
	SelectRetention        string
	SelectModel            string
	InvalidChat            string
	InvalidAction          string
	ProvideCorrections     string
	TaskURLRequired        string
	UnsupportedTaskMode    string
	DefaultProfileRequired string
	EndpointRequired       string
	DefaultModelsRequired  string
	AnalysisRemoved        string
	TaskNotFound           string
	InvalidTask            string
}

var Analysis struct {
	Chapters             string
	LiveProgressMismatch string
	InvalidCommand       string
	IncompleteFence      string
	ExpectedObject       string
	MissingArray         string
	InvalidArray         string
	UnknownType          string
	InvalidCommandRange  string
	InvalidCommandType   string
	IncompleteDiscovery  string
	InvalidEvent         string
	MissingFirstChapter  string
	Block                string
	Scanning             string
	ScanFailed           string
	InvalidDecision      string
	FindingCandidates    string
	Classifying          string
	Command              string
	FullScan             string
	Keywords             string
	InvalidFocus         string
	MissingTags          string
	MissingSummary       string
	InvalidRange         string
	UnknownTag           string
	EmptyRange           string
}

var Chat struct {
	EventNotFound      string
	InvalidRange       string
	NoTranscript       string
	PolishQuestion     string
	InvalidQuestion    string
	SelectAnalysis     string
	ReadHistory        string
	OutOfScope         string
	InvalidCitation    string
	IncompleteRule     string
	DraftNotFound      string
	DraftProcessed     string
	NoDraft            string
	DuplicateChapter   string
	Revision           string
	CorrectionRevision string
	ReplacementCount   string
	InvalidReplacement string
	Corrections        string
	ReplacementTooLong string
	NoMatches          string
	Changes            string
	AnalysisNotFound   string
	SelectEvent        string
	NoQuote            string
	UnsupportedEdit    string
	PolishDraft        string
	KeepOriginal       string
}

var Guide struct {
	ClipAndMark string
	Mark        string
	Review      string
	Chapters    string
	Highlights  string
	Rules       string
	NoEvents    string
}

var Job struct {
	Pending               string
	RecordingNotFound     string
	AudioCacheWarning     string
	InvalidVideoURL       string
	InvalidMode           string
	MissingTimestamps     string
	LocalCaptions         string
	ResumeURLRequired     string
	FinishLiveFirst       string
	Paused                string
	ResumePending         string
	RemoveWaitingAnalyses string
	UnsupportedAction     string
	StateChanged          string
	ImportedCaptions      string
	MissingAudio          string
	FetchingMetadata      string
	StillLive             string
	FindingCaptions       string
	NoCaptions            string
	SpeechUnavailable     string
	UnknownDuration       string
	DownloadingAudio      string
	SpeechSource          string
	Transcribing          string
	NoSpeech              string
	IncompleteTranscript  string
	SelectAnalysis        string
	EmptyTranscript       string
	TranscriptSaved       string
	LiveTranscriptSaved   string
	TranscriptionStopped  string
	ReusingTranscript     string
	SelectAnalysisModel   string
	SelectSpeechModel     string
	ModelNameTooLong      string
	TokenTooLong          string
	MissingSource         string
	ReadRecording         string
	HealthCheckBusy       string
	CaptionOutOfRange     string
	LoadingProgress       string
	MissingTranscript     string
	Stopped               string
	VersionNotFound       string
	WaitingForAnalysis    string
	RemoveLinkedJobs      string
	RemoveDependentJobs   string
	SegmentNotReady       string
	MissingLiveChunk      string
	InvalidTranscriptID   string
	ReadTranscript        string
	SourceRemoved         string
	WaitingForTranscript  string
}

var Live struct {
	AlreadyRecording     string
	AlreadyFinished      string
	CannotSwitchURL      string
	ConnectingResume     string
	Saving               string
	ReconnectPending     string
	CannotRetry          string
	Connecting           string
	Recording            string
	Reconnecting         string
	Source               string
	NoSpeech             string
	ModelSource          string
	Chunk                string
	TranscriptionFailed  string
	Gap                  string
	TimeOrigin           string
	WaitingForTranscript string
	URLRequired          string
	InvalidWindow        string
	MissingProfile       string
	Title                string
}

var Media struct {
	Laughter, Scream, Cry, Applause, Gasp, Shout, SoundHint string
	InvalidToolPath                                         string
	UpdaterBusy                                             string
	UpdaterFailed                                           string
	DownloaderMissing                                       string
	Node                                                    string
	MissingTool                                             string
	UpdateDownloader                                        string
	CheckFailed                                             string
	CheckTimedOut                                           string
	UnknownVersion                                          string
	NotLive                                                 string
	Disconnected                                            string
	DownloadFailed                                          string
	Unavailable                                             string
	ManualCaptions                                          string
	AutomaticCaptions                                       string
	DecodeFailed                                            string
	Chunk                                                   string
	ChunkFailed                                             string
	VADFailed                                               string
	VoiceSpan                                               string
}

var Model struct {
	NotConfigured     string
	RequestFailed     string
	DNSFailed         string
	Unreachable       string
	Refused           string
	Busy              string
	Conflict          string
	HTTPError         string
	InvalidResponse   string
	MissingList       string
	MissingResult     string
	MissingTimestamps string
	InvalidTimestamps string
	InvalidObject     string
}

var Patterns struct {
	TagSeparator, KeywordSeparators, Punctuation string
	Clip                                         string
	Mark                                         string
	Negative                                     string
	Quote                                        string
}

var Profile struct {
	SharedTooLong      string
	NameRequired       string
	NeedAnalysis       string
	InvalidContext     string
	Coarse             string
	Standard           string
	Detailed           string
	InvalidDetail      string
	Lenient            string
	Strict             string
	InvalidThreshold   string
	TooLong            string
	TooManyRules       string
	InvalidRule        string
	DuplicateRule      string
	InvalidRuleContext string
	DefaultName        string
	ReadOnly           string
	CannotDelete       string
	Missing            string
}

var Setup struct {
	InvalidPassword   string
	InvalidEndpoint   string
	InvalidSecret     string
	AlreadyConfigured string
	ProviderRequired  string
	InvalidConfig     string
	ConfigChanged     string
	Closed            string
	StartFailed       string
	InvalidToken      string
	PasswordMismatch  string
	SaveConfig        string
	SavePassword      string
	LoadPassword      string
}

var resources = map[string]any{
	"api.json":      &API,
	"analysis.json": &Analysis,
	"chat.json":     &Chat,
	"guide.json":    &Guide,
	"job.json":      &Job,
	"live.json":     &Live,
	"media.json":    &Media,
	"model.json":    &Model,
	"patterns.json": &Patterns,
	"profile.json":  &Profile,
	"setup.json":    &Setup,
}

func init() {
	for name, dst := range resources {
		data, err := catalog.ReadFile("zh-TW/" + name)
		if err != nil {
			panic(err)
		}
		if err := json.Unmarshal(data, dst); err != nil {
			panic(name + ": " + err.Error())
		}
	}
}
