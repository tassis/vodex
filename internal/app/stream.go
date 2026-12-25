package app

import (
	"context"
	"fmt"
	"os/exec"
	"time"

	"yt-marker/assets/locale"
	"yt-marker/internal/media"
	"yt-marker/internal/provider"
)

func (j *job) readStream(ctx context.Context, vid string, ready func() error, send func(audioPiece) error) error {
	ff, e := media.LookPath("ffmpeg")
	if e != nil {
		return e
	}
	meta, e := j.videos.LiveStream(ctx, vid)
	if e != nil {
		return e
	}
	if meta.Title != "" {
		if _, e = j.db.ExecContext(ctx, "UPDATE jobs SET title=? WHERE id=? AND vid=? AND title=vid", fmt.Sprintf(locale.Live.Title, meta.Title), j.id, vid); e != nil {
			return e
		}
	}
	return streamPCM(ctx, ff, meta.URL, ready, send)
}

// Keep refreshing the idle timeout on bytes, independently of the ASR batch
// interval. A canceled capture still flushes the final short batch.
func streamPCM(ctx context.Context, ff, src string, ready func() error, send func(audioPiece) error) error {
	reader, stop := context.WithCancel(ctx)
	defer stop()
	cmd := exec.CommandContext(reader, ff, "-nostdin", "-loglevel", "error", "-protocol_whitelist", "http,https,tcp,tls,crypto", "-rw_timeout", "15000000", "-live_start_index", "-1", "-i", src, "-vn", "-ac", "1", "-ar", "16000", "-f", "s16le", "pipe:1")
	stdout, e := cmd.StdoutPipe()
	if e != nil {
		return e
	}
	if e = cmd.Start(); e != nil {
		return e
	}
	defer func() { stop(); cmd.Wait() }()
	first := true
	var at int64
	const chunk = 30 * 32000
	for {
		buf := make([]byte, chunk)
		n := 0
		for n < len(buf) {
			timer := time.AfterFunc(20*time.Second, stop)
			count, err := stdout.Read(buf[n:])
			timer.Stop()
			if count > 0 && n == 0 {
				at = time.Now().UnixMilli()
				if first {
					if e = ready(); e != nil {
						return e
					}
				}
			}
			n += count
			if err != nil || count == 0 {
				break
			}
		}
		n -= n % 2
		if n > 0 {
			if e = send(audioPiece{buf[:n], first, at}); e != nil {
				return e
			}
			first = false
		}
		if n < chunk || reader.Err() != nil {
			return provider.ErrDisconnected
		}
	}
}
