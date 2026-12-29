// SPDX-License-Identifier: MIT
package system

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/MinimaxFlora/zerotools/internal/i18n"
)

var httpClient = &http.Client{Timeout: 10 * time.Minute}

// Download writes to a sibling temp file and renames, so failures never truncate the destination.
func Download(ctx context.Context, url, out string) error {
	return DownloadProgress(ctx, url, out, nil)
}

// DownloadProgress retries transient mirror failures with HTTP Range resume instead of restarting from zero.
func DownloadProgress(ctx context.Context, url, out string, progress func(done, total int64)) error {
	tmp := out + ".part"
	var lastErr error
	for attempt := 0; attempt < 4; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				os.Remove(tmp)
				return ctx.Err()
			case <-time.After(time.Duration(attempt) * 2 * time.Second):
			}
		}
		done, err := downloadOnce(ctx, url, tmp, progress)
		if err == nil {
			return os.Rename(tmp, out)
		}
		lastErr = err
		if ctx.Err() != nil {
			os.Remove(tmp)
			return ctx.Err()
		}
		if done == 0 {
			os.Remove(tmp)
		}
	}
	os.Remove(tmp)
	return lastErr
}

// downloadOnce resumes from bytes already in tmp when the server honours Range.
func downloadOnce(ctx context.Context, url, tmp string, progress func(done, total int64)) (int64, error) {
	var offset int64
	if st, err := os.Stat(tmp); err == nil {
		offset = st.Size()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return offset, err
	}
	req.Header.Set("User-Agent", "zerotools/"+Version)
	if offset > 0 {
		req.Header.Set("Range", "bytes="+strconv.FormatInt(offset, 10)+"-")
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return offset, err
	}
	defer resp.Body.Close()
	appendMode := offset > 0 && resp.StatusCode == http.StatusPartialContent
	if resp.StatusCode != http.StatusOK && !appendMode {
		return offset, i18n.Errf("download.failed", url, resp.Status)
	}
	if !appendMode {
		offset = 0
	}
	flag := os.O_CREATE | os.O_WRONLY
	if appendMode {
		flag |= os.O_APPEND
	} else {
		flag |= os.O_TRUNC
	}
	f, err := os.OpenFile(tmp, flag, 0o600)
	if err != nil {
		return offset, err
	}
	total := resp.ContentLength
	if total > 0 {
		total += offset
	}
	var body io.Reader = resp.Body
	if progress != nil {
		body = &progressReader{r: resp.Body, done: offset, total: total, last: offset, fn: progress}
	}
	written, err := io.Copy(f, body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return offset + written, err
}

func SHA256File(file string) (string, error) {
	f, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// VerifySHA256Sums checks file against its named line in a sha256sums file.
func VerifySHA256Sums(file, sumsFile, asset string) error {
	b, err := os.ReadFile(sumsFile)
	if err != nil {
		return err
	}
	for _, line := range strings.Split(string(b), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && strings.TrimPrefix(fields[1], "*") == asset {
			got, err := SHA256File(file)
			if err != nil {
				return err
			}
			if !strings.EqualFold(got, fields[0]) {
				return i18n.Errf("download.checksum_mismatch")
			}
			return nil
		}
	}
	return i18n.Errf("download.empty_checksum")
}

// VerifySHA256 checks file against the first field of a sha256sum file.
func VerifySHA256(file, sumFile string) error {
	b, err := os.ReadFile(sumFile)
	if err != nil {
		return err
	}
	fields := strings.Fields(string(b))
	if len(fields) == 0 {
		return i18n.Errf("download.empty_checksum")
	}
	got, err := SHA256File(file)
	if err != nil {
		return err
	}
	if !strings.EqualFold(got, fields[0]) {
		return i18n.Errf("download.checksum_mismatch")
	}
	return nil
}

type progressReader struct {
	r     io.Reader
	done  int64
	total int64
	last  int64
	fn    func(done, total int64)
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.done += int64(n)
	if p.done-p.last >= 256<<10 || err == io.EOF {
		p.last = p.done
		p.fn(p.done, p.total)
	}
	return n, err
}
