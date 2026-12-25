package app

import (
	"encoding/json"
	"time"

	"yt-marker/internal/provider"
)

type retryState struct {
	Step      string `json:"step"`
	Count     int    `json:"count"`
	Limit     int    `json:"limit"`
	Reason    string `json:"reason"`
	Next      int64  `json:"next"`
	Recovered bool   `json:"recovered"`
}

// One budget per inference unit. Save the deadline before sleeping so a
// process restart resumes the same backoff without replaying earlier units.
func (j *job) infer(phase, step string, request func() error) error {

	state, err := j.retryState(phase)
	if err != nil {
		return err
	}
	// A manual resume starts a fresh budget after an exhausted failure.
	if state.Count > 0 && !state.Recovered && state.Next == 0 {
		if err := j.writeRetry(phase, nil); err != nil {
			return err
		}
	}
	if state.Step != step || state.Next == 0 {
		state = retryState{Step: step, Limit: len(j.retryDelays)}
	}
	for {
		if state.Next > 0 {
			select {
			case <-j.ctx.Done():
				return j.ctx.Err()
			case <-time.After(time.Until(time.UnixMilli(state.Next))):
			}
		}
		if err := j.ctx.Err(); err != nil {
			return err
		}
		err := j.scheduledRequest(phase, request)
		if j.ctx.Err() != nil {
			return j.ctx.Err()
		}
		again := provider.IsRetryable(err) && state.Count < len(j.retryDelays)
		if !again && state.Count == 0 {
			return err
		}
		state.Next = 0
		state.Recovered = err == nil
		if err != nil {
			state.Reason = err.Error()
		}
		if again {
			state.Next = time.Now().Add(j.retryDelays[state.Count]).UnixMilli()
			state.Count++
		}
		if e := j.writeRetry(phase, &state); e != nil {
			return e
		}
		if !again {
			return err
		}
	}
}

// Limit queued model judgments per request, so a multi-hour archive yields
// between windows. Never hold the slot during retry backoff or ASR work.
func (j *job) scheduledRequest(phase string, request func() error) error {

	if phase == "judge" {
		for {
			if err := j.waitForASR(); err != nil {
				return err
			}
			select {
			case <-j.ctx.Done():
				return j.ctx.Err()
			case j.judgeSlot <- struct{}{}:
			}
			if !j.liveASR.Load() {
				break
			}
			<-j.judgeSlot
		}
		defer func() { <-j.judgeSlot }()
	} else if j.mode != "live" {
		if err := j.waitForASR(); err != nil {
			return err
		}
	}
	return request()
}

func (j *job) retryState(phase string) (retryState, error) {
	var state retryState
	query := "SELECT transcribe_retry FROM jobs WHERE id=?"
	if phase == "judge" {
		query = "SELECT judge_retry FROM jobs WHERE id=?"
	}
	var raw []byte
	if err := j.db.QueryRowContext(j.ctx, query, j.id).Scan(&raw); err != nil {
		return state, err
	}
	err := json.Unmarshal(raw, &state)
	return state, err
}

func (j *job) writeRetry(phase string, state *retryState) error {
	raw, err := json.Marshal(state)
	if err != nil {
		return err
	}
	query := "UPDATE jobs SET transcribe_retry=? WHERE id=?"
	if phase == "judge" {
		query = "UPDATE jobs SET judge_retry=? WHERE id=?"
	}
	_, err = j.db.ExecContext(j.ctx, query, string(raw), j.id)
	return err
}

func (j *job) Judge(step string, attempt func() error) error {
	return j.infer("judge", step, attempt)
}
