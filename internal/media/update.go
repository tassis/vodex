package media

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "crypto/sha512"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"time"

	openpgp "github.com/ProtonMail/go-crypto/openpgp/v2"
)

// Official yt-dlp release signing key from https://github.com/yt-dlp/yt-dlp/blob/master/public.key
// AC0C BBE6 848D 6A87 3464 AF4E 57CF 6593 3B5A 7581
//
//go:embed yt-dlp.asc
var signingKey []byte

const (
	latestRelease = "https://api.github.com/repos/yt-dlp/yt-dlp/releases/latest"
	releaseBase   = "https://github.com/yt-dlp/yt-dlp/releases/download/"
	artifact      = "yt-dlp_linux"
	maxBinary     = 128 << 20
)

var releaseTag = regexp.MustCompile(`^\d{4}\.\d{2}\.\d{2}(?:\.\d+)?$`)
var ErrUpdating = errors.New("yt-dlp update already in progress")

type UpdateResult struct {
	Version string `json:"version"`
	Changed bool   `json:"changed"`
}

// No URLs or destination paths come from the HTTP request.
func UpdateDownloader(ctx context.Context, dir string) (UpdateResult, error) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return UpdateResult{}, errors.New("the managed yt-dlp build requires Linux amd64")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	client := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) < 6 && req.URL.Scheme == "https" {
			switch req.URL.Host {
			case "github.com", "objects.githubusercontent.com", "release-assets.githubusercontent.com":
				return nil
			}
		}
		return errors.New("unexpected release redirect")
	}}
	return update(ctx, client, managedPath(dir))
}

func update(ctx context.Context, client *http.Client, path string) (UpdateResult, error) {
	var result UpdateResult
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return result, err
	}
	// Coordinate updates across Web and CLI without locking running downloads.
	lock, err := os.Open(dir)
	if err != nil {
		return result, err
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return result, ErrUpdating
		}
		return result, err
	}
	var meta, sums, sig bytes.Buffer
	if err = fetch(ctx, client, latestRelease, &meta, 2<<20); err != nil {
		return result, err
	}
	var release struct {
		Tag string `json:"tag_name"`
	}
	if json.Unmarshal(meta.Bytes(), &release) != nil || !releaseTag.MatchString(release.Tag) {
		return result, errors.New("invalid yt-dlp release metadata")
	}
	base := releaseBase + release.Tag + "/"
	if err = fetch(ctx, client, base+"SHA2-256SUMS", &sums, 1<<20); err != nil {
		return result, err
	}
	if err = fetch(ctx, client, base+"SHA2-256SUMS.sig", &sig, 16<<10); err != nil {
		return result, err
	}
	digest, err := verifiedDigest(sums.Bytes(), sig.Bytes())
	if err != nil {
		return result, err
	}
	result.Version = release.Tag
	if installed(path, digest) {
		return result, nil
	}
	err = install(ctx, path, release.Tag, digest, func(w io.Writer) error {
		return fetch(ctx, client, base+artifact, w, maxBinary)
	})
	result.Changed = err == nil
	return result, err
}

func fetch(ctx context.Context, client *http.Client, url string, dst io.Writer, limit int64) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "vodex-updater")
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("fetch %s: %w", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("fetch %s: HTTP %d", url, resp.StatusCode)
	}
	n, err := io.Copy(dst, io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return err
	}
	if n > limit {
		return fmt.Errorf("download exceeds size limit: %s", url)
	}
	return nil
}

func verifiedDigest(sums, sig []byte) ([]byte, error) {
	keys, err := openpgp.ReadArmoredKeyRing(bytes.NewReader(signingKey))
	if err != nil {
		return nil, err
	}
	if _, _, err = openpgp.VerifyDetachedSignature(keys, bytes.NewReader(sums), bytes.NewReader(sig), nil); err != nil {
		return nil, fmt.Errorf("invalid yt-dlp checksum signature: %w", err)
	}
	for line := range strings.SplitSeq(string(sums), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[1] == artifact && len(fields[0]) == 2*sha256.Size {
			return hex.DecodeString(fields[0])
		}
	}
	return nil, errors.New("missing yt-dlp release checksum")
}

func installed(path string, digest []byte) bool {
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0100 == 0 || st.Size() > maxBinary {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	_, err = io.Copy(h, f)
	return err == nil && bytes.Equal(h.Sum(nil), digest)
}

// Never execute a candidate before its signed checksum matches. Rename on
// the same filesystem so a failed update cannot truncate the current tool.
func install(ctx context.Context, path, version string, digest []byte, download func(io.Writer) error) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".yt-dlp-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	h := sha256.New()
	err = download(io.MultiWriter(f, h))
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	if !bytes.Equal(h.Sum(nil), digest) {
		return errors.New("yt-dlp checksum mismatch")
	}
	if err = os.Chmod(f.Name(), 0700); err != nil {
		return err
	}
	out, err := Run(ctx, probeTimeout, f.Name(), "--ignore-config", "--no-plugin-dirs", "--js-runtimes", "node", "--version")
	if err != nil {
		return fmt.Errorf("yt-dlp self-test: %w", err)
	}
	if strings.TrimSpace(string(out)) != version {
		return errors.New("yt-dlp release version mismatch")
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
