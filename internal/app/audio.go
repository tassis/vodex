package app

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"syscall"

	"yt-marker/assets/locale"
	"yt-marker/internal/domain"
	"yt-marker/internal/store/db"
)

func (s *Service) audioPath(id int64) string {
	return filepath.Join(s.dir, "recordings", strconv.FormatInt(id, 10))
}

func (s *Service) indexAudio(ctx context.Context, id int64, pinned bool) error {
	info, err := os.Stat(s.audioPath(id))
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT OR IGNORE INTO recordings(id,vid,title,duration,bytes,pinned) SELECT id,vid,title,audio_duration,?,? FROM jobs WHERE id=?`, info.Size(), pinned, id)
	return err
}

func (j *job) keepRecording(audio string) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if info, e := os.Stat(audio); e == nil && j.vid != "" {
		if ok, e := j.refreshLink(info); e != nil || ok {
			return e
		}
	}
	if !j.keepAudio && j.Service.cfg.RetainAudio == 0 {
		return nil
	}
	path := j.audioPath(j.id)
	if err := os.Link(audio, path); err != nil && !os.IsExist(err) {
		return err
	}
	if err := j.indexAudio(j.ctx, j.id, j.keepAudio); err != nil {
		return err
	}

	return j.pruneAudio()
}

func (s *Service) AudioLibrary(ctx context.Context) (map[string]any, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id,vid,title,duration,bytes,pinned FROM recordings ORDER BY seq DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []domain.Recording{}
	for rows.Next() {
		var a domain.Recording
		if err = rows.Scan(&a.ID, &a.Vid, &a.Title, &a.Duration, &a.Bytes, &a.Pinned); err != nil {
			return nil, err
		}
		list = append(list, a)
	}
	var fs syscall.Statfs_t
	if err = syscall.Statfs(s.dir, &fs); err != nil {
		return nil, err
	}
	return map[string]any{"items": list, "free": fs.Bavail * uint64(fs.Bsize)}, rows.Err()
}

func (s *Service) DeleteAudio(ctx context.Context, id int64) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var found bool
	if err := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM recordings WHERE id=?)", id).Scan(&found); err != nil {
		return false, err
	}
	if !found {
		return false, errors.New(locale.Job.RecordingNotFound)
	}
	return true, s.deleteAudio(id)
}

func (s *Service) PinAudio(ctx context.Context, id int64, pinned bool) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.ExecContext(ctx, "UPDATE recordings SET pinned=? WHERE id=?", pinned, id)
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return false, errors.New(locale.Job.RecordingNotFound)
	}
	return true, s.pruneAudio()
}

func (s *Service) TranscribeAudio(ctx context.Context, id int64, asr, request string) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var vid, title string
	if err := s.db.QueryRowContext(ctx, "SELECT vid,title FROM recordings WHERE id=?", id).Scan(&vid, &title); err != nil {
		return 0, errors.New(locale.Job.RecordingNotFound)
	}
	return s.create(ctx, vid, title, "retranscribe", "", &domain.Selection{ASR: asr, Request: request, Only: true, Recording: id}, 0)
}

// Called with the queue locked (or during startup). Only unlink the
// library's entry. Running and queued jobs have their own hard links.
func (s *Service) deleteAudio(id int64) error {
	if e := os.Remove(s.audioPath(id)); e != nil && !os.IsNotExist(e) {
		return e
	}
	_, e := s.db.Exec("DELETE FROM recordings WHERE id=?", id)
	return e
}

func (s *Service) pruneAudio() error {
	for {
		var id int64
		err := s.db.QueryRow("SELECT coalesce((SELECT id FROM recordings WHERE pinned=0 ORDER BY seq DESC LIMIT 1 OFFSET ?),0)", s.cfg.RetainAudio).Scan(&id)
		if err != nil || id == 0 {
			return err
		}
		if err = s.deleteAudio(id); err != nil {
			return err
		}
	}
}

func (j *job) cachedAudio(target string) (float64, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	var id int64
	var duration float64
	err := j.db.QueryRowContext(j.ctx, "SELECT id,duration FROM recordings WHERE vid=? ORDER BY seq DESC LIMIT 1", j.vid).Scan(&id, &duration)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if err = os.Link(j.audioPath(id), target); os.IsNotExist(err) {
		return 0, nil
	} else if err != nil {
		return 0, err
	}
	if err = j.setDuration(duration); err != nil {
		os.Remove(target)
		return 0, err
	}
	return duration, nil
}

// Queued ASR variants must outlive eviction, even when retention is zero.
func (j *job) pinQueued(audio string, duration float64) error {
	if j.vid == "" {
		return nil
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	tx, err := j.db.BeginTx(j.ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := j.queries.WithTx(tx)
	waiting, err := q.WaitingForAudio(j.ctx, db.WaitingForAudioParams{Vid: j.vid, ID: j.id})
	if err != nil {
		return err
	}
	for _, id := range waiting {
		folder := j.files.JobDir(id)
		if err = os.MkdirAll(folder, 0700); err != nil {
			return err
		}
		path := filepath.Join(folder, "audio")
		if err = os.Link(audio, path); err != nil && !os.IsExist(err) {
			return err
		}
		if err = q.SetDuration(j.ctx, db.SetDurationParams{ID: id, AudioDuration: duration}); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (j *job) finishAudio() error {
	path := filepath.Join(j.files.JobDir(j.id), "audio")
	info, e := os.Stat(path)
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	duration, err := j.queries.JobDuration(j.ctx, j.id)
	if duration <= 0 || err != nil {
		return err
	}
	if e = j.pinQueued(path, duration); e != nil {
		return e
	}
	if j.mode == "retranscribe" {
		return j.touchRecording(info)
	}
	return j.keepRecording(path)
}

func (j *job) touchRecording(info os.FileInfo) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	_, err := j.refreshLink(info)
	return err
}

func (j *job) refreshLink(info os.FileInfo) (bool, error) {
	var id int64
	e := j.db.QueryRow("SELECT id FROM recordings WHERE vid=? ORDER BY seq DESC LIMIT 1", j.vid).Scan(&id)
	if e == sql.ErrNoRows {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	stored, e := os.Stat(j.audioPath(id))
	if e != nil || !os.SameFile(info, stored) {
		return false, nil
	}
	_, e = j.db.Exec("UPDATE recordings SET seq=(SELECT max(seq)+1 FROM recordings),pinned=max(pinned,?) WHERE id=?", j.keepAudio, id)
	return true, e
}

func (j *job) releaseAudio() {
	e := j.finishAudio()
	if e == nil {
		e = os.RemoveAll(j.files.JobDir(j.id))
	}
	if e != nil {
		log.Printf("job %d audio cache: %v", j.id, e)
		_, _ = j.db.Exec("UPDATE jobs SET cleanup=1,cache_warning=? WHERE id=?", locale.Job.AudioCacheWarning, j.id)
		return
	}
	_, _ = j.db.ExecContext(j.ctx, "UPDATE jobs SET cleanup=0,cache_warning='' WHERE id=?", j.id)
}

func (s *Service) recoverAudio() error {
	ctx := context.Background()
	rows, err := s.queries.PendingAudio(ctx)
	if err != nil {
		return err
	}
	for _, row := range rows {
		j := job{Service: s, ctx: ctx, id: row.ID, vid: row.Vid, mode: row.Mode, keepAudio: row.Pinned != 0}
		j.releaseAudio()
	}
	return nil
}

func (j *job) setDuration(seconds float64) error {
	return j.queries.SetDuration(j.ctx, db.SetDurationParams{ID: j.id, AudioDuration: seconds})
}

func (j *job) cleanWork() {
	// A failed audio retention step must keep its only remaining link.
	var pending bool
	if err := j.db.QueryRow("SELECT cleanup FROM jobs WHERE id=?", j.id).Scan(&pending); err != nil || pending {
		return
	}
	if err := os.RemoveAll(j.files.JobDir(j.id)); err != nil {
		log.Printf("cleaning up job %d: %v", j.id, err)
	}
}
