// Package omlx implements the model API used by the local oMLX server.
package omlx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"sort"
	"strings"
	"time"

	"yt-marker/internal/domain"
	"yt-marker/internal/provider"
)

// Client is shared by all jobs. The requested model belongs to each call.
type Client struct{ endpoint, secret string }

func (Client) Name() string { return "oMLX" }

func New(endpoint, secret string) *Client {
	return &Client{endpoint: endpoint, secret: secret}
}

var _ provider.ModelProvider = (*Client)(nil)

var client = http.Client{Timeout: 15 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (c Client) call(ctx context.Context, path, typ string, body io.Reader, out any) error {
	if c.endpoint == "" {
		return errors.New("伺服器尚未設定 oMLX，請聯絡管理者")
	}
	method := "GET"
	if body != nil {
		method = "POST"
	}
	req, e := http.NewRequestWithContext(ctx, method, c.endpoint+path, body)
	if e != nil {
		return errors.New("無法建立 oMLX 請求，請聯絡管理者")
	}
	if c.secret != "" {
		req.Header.Set("Authorization", "Bearer "+c.secret)
	}
	if typ != "" {
		req.Header.Set("Content-Type", typ)
	}
	r, e := client.Do(req)
	if e != nil {
		var dns *net.DNSError
		if errors.As(e, &dns) {
			return provider.Retryable(errors.New("伺服器無法解析 oMLX 位址，請聯絡管理者"))
		}
		return provider.Retryable(errors.New("無法連上 oMLX，請稍後重試或聯絡管理者"))
	}
	defer r.Body.Close()
	if r.StatusCode == 401 || r.StatusCode == 403 {
		return errors.New("oMLX 拒絕連線，請聯絡管理者")
	}
	if r.StatusCode == http.StatusConflict {
		var reply struct{ Error struct{ Message string } }
		if json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&reply) == nil && strings.Contains(strings.ToLower(reply.Error.Message), "busy") {
			return provider.Retryable(errors.New("oMLX 模型忙碌，請等待現有請求結束（HTTP 409）"))
		}
		return errors.New("oMLX 請求與目前設定衝突（HTTP 409）")
	}
	if r.StatusCode == 408 || r.StatusCode == 429 || r.StatusCode >= 500 {
		return provider.Retryable(fmt.Errorf("oMLX %s HTTP %d", path, r.StatusCode))
	}
	if r.StatusCode/100 != 2 {
		return fmt.Errorf("oMLX %s HTTP %d，請檢查 API 及模型 ID", path, r.StatusCode)
	}
	if json.NewDecoder(io.LimitReader(r.Body, 64<<20)).Decode(out) != nil {
		return provider.Retryable(errors.New("oMLX 回傳格式錯誤"))
	}
	return nil
}

func (c Client) Models(ctx context.Context) ([]provider.Model, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var v struct{ Data []provider.Model }
	if e := c.call(ctx, "/models", "", nil, &v); e != nil {
		return nil, e
	}
	if v.Data == nil {
		return nil, errors.New("找不到模型清單")
	}
	sort.Slice(v.Data, func(i, k int) bool { return v.Data[i].ID < v.Data[k].ID })
	return v.Data, nil
}

func (c Client) Chat(ctx context.Context, model, prompt string, msg []byte, limit int) (string, error) {
	body, _ := json.Marshal(map[string]any{"model": model, "temperature": 0, "max_tokens": limit, "chat_template_kwargs": map[string]bool{"enable_thinking": false}, "messages": []map[string]string{{"role": "system", "content": prompt}, {"role": "user", "content": string(msg)}}})
	var result struct {
		Choices []struct{ Message struct{ Content string } }
	}
	if e := c.call(ctx, "/chat/completions", "application/json", bytes.NewReader(body), &result); e != nil {
		return "", e
	}
	if len(result.Choices) == 0 {
		return "", provider.Retryable(errors.New("oMLX 未傳回判讀結果"))
	}
	return result.Choices[0].Message.Content, nil
}

func (c Client) Transcribe(ctx context.Context, model string, wav []byte) ([]domain.Cue, error) {
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	w.WriteField("model", model)
	w.WriteField("response_format", "json")
	if strings.Contains(strings.ToLower(model), "whisper") {
		w.WriteField("word_timestamps", "true")
		w.WriteField("language", "zh")
	}
	part, e := w.CreateFormFile("file", "chunk.wav")
	if e != nil {
		return nil, e
	}
	part.Write(wav)
	w.Close()
	var v struct {
		Text     string
		Segments []domain.Cue
	}
	if e = c.call(ctx, "/audio/transcriptions", w.FormDataContentType(), &b, &v); e != nil {
		return nil, e
	}
	if len(v.Segments) == 0 && v.Text != "" {
		return nil, errors.New("語音模型未提供時間戳，請改選 Whisper")
	}
	return timedSpeech(v.Segments)
}

func timedSpeech(segments []domain.Cue) ([]domain.Cue, error) {
	speech := segments[:0]
	for _, seg := range segments {
		// Whisper can finish a window with an empty, zero-length segment.
		if strings.TrimSpace(seg.Text) == "" {
			continue
		}
		if seg.End < seg.Start || seg.Start < 0 || seg.End == 0 {
			return nil, provider.Retryable(errors.New("語音模型回傳無效的時間戳"))
		}
		if seg.End == seg.Start {
			// Keep the segment anchor, but don't claim word-level precision.
			seg.Words = nil
		}
		speech = append(speech, seg)
	}
	return speech, nil
}
