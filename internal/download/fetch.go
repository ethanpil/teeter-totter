package download

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/store"
)

const (
	maxFailures  = 12               // in a row without receiving anything
	maxBackoff   = 30 * time.Second // between tries of one address
	maxServerAsk = 10 * time.Minute // longest Retry-After worth waiting for
	maxDamaged   = 3                // complete downloads with a wrong checksum
)

var (
	errStalled  = errors.New("no data arrived for a while")
	errChecksum = errors.New("the checksum does not match")
)

// sourceError means that this address will not deliver the file, now or later.
type sourceError struct {
	reason  string
	missing bool // the server does not have the file
}

func (e *sourceError) Error() string { return e.reason }

// waitError carries the pause a server asked for.
type waitError struct {
	status string
	wait   time.Duration
}

func (e *waitError) Error() string { return "server answered " + e.status }

// localError is a problem on this computer; another address would not help.
type localError struct{ error }

func (e localError) Unwrap() error { return e.error }

type source struct {
	url     string
	dead    bool
	missing bool // dead, because the server does not have the file
	fails   int
	ready   time.Time // not before
}

// fetcher downloads one file.
type fetcher struct {
	client  *http.Client
	stall   time.Duration
	backoff func(fails int) time.Duration
	item    Item
	done    func(delta int64) // bytes gained, or lost when starting again
	check   func(bool)        // true while data already on disk is being read

	part *os.File
	hash hash.Hash
	size int64 // of part
}

func backoff(fails int) time.Duration {
	d := min(time.Second<<min(fails-1, 10), maxBackoff)
	return d/2 + rand.N(d/2+1) // so that many computers do not come back together
}

// run leaves a complete, verified file at item.Path, or a .part file that the
// next run continues.
func (f *fetcher) run(ctx context.Context) error {
	if err := f.open(ctx); err != nil {
		return err
	}
	err := f.fill(ctx)
	if err == nil {
		err = localWrap(f.part.Sync())
	}
	err = errors.Join(err, localWrap(f.part.Close()))
	if err != nil {
		return err
	}
	return localWrap(store.Rename(f.partPath(), f.item.Path))
}

func localWrap(err error) error {
	if err == nil {
		return nil
	}
	return localError{err}
}

func (f *fetcher) partPath() string { return f.item.Path + store.PartSuffix }

// open prepares the partial file and hashes what is already there.
func (f *fetcher) open(ctx context.Context) error {
	if err := os.MkdirAll(filepath.Dir(f.item.Path), 0o755); err != nil {
		return localError{err}
	}
	part, err := os.OpenFile(f.partPath(), os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return localError{err}
	}
	f.part, f.hash = part, sha256.New()
	if err := f.resume(ctx); err != nil {
		return errors.Join(err, part.Close())
	}
	return nil
}

func (f *fetcher) resume(ctx context.Context) error {
	st, err := f.part.Stat()
	if err != nil {
		return localError{err}
	}
	if st.Size() > f.item.Bytes {
		return f.restart()
	}
	if st.Size() == 0 {
		return nil
	}
	f.check(true)
	defer f.check(false)
	buf := make([]byte, 1<<20)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := f.part.Read(buf)
		f.hash.Write(buf[:n])
		f.size += int64(n)
		f.done(int64(n))
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return localError{err}
		}
	}
}

// restart throws away the partial data.
func (f *fetcher) restart() error {
	if err := f.part.Truncate(0); err != nil {
		return localError{err}
	}
	if _, err := f.part.Seek(0, io.SeekStart); err != nil {
		return localError{err}
	}
	f.hash.Reset()
	f.done(-f.size)
	f.size = 0
	return nil
}

// fill gets the missing bytes from the first address that works. An address that
// fails steps aside for a while, so the next one takes over at once.
func (f *fetcher) fill(ctx context.Context) error {
	sources := make([]*source, len(f.item.URLs))
	for i, u := range f.item.URLs {
		sources[i] = &source{url: u}
	}
	var last error
	failures, damaged := 0, 0
	for {
		if f.size == f.item.Bytes {
			if f.verified() {
				return nil
			}
			last = errChecksum
			damaged++
			if err := f.restart(); err != nil {
				return err
			}
		}
		s := next(sources)
		if s == nil || failures >= maxFailures || damaged >= maxDamaged {
			return giveUp(sources, last)
		}
		if err := sleepUntil(ctx, s.ready); err != nil {
			return err
		}
		fresh, before := f.size == 0, f.size
		err := f.request(ctx, s.url)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var local localError
		if errors.As(err, &local) {
			return err
		}
		if err == nil {
			if fresh && !f.verified() {
				s.dead = true // a whole file from this address, and it is the wrong one
			}
			continue
		}
		last = fmt.Errorf("%s: %w", s.url, err)
		if f.size > before {
			failures, s.fails = 0, 0
		}
		failures++
		f.penalise(s, err)
	}
}

func (f *fetcher) verified() bool {
	return f.size == f.item.Bytes && hex.EncodeToString(f.hash.Sum(nil)) == f.item.SHA256
}

func (f *fetcher) penalise(s *source, err error) {
	var gone *sourceError
	var asked *waitError
	s.fails++
	wait := f.backoff(s.fails)
	switch {
	case errors.As(err, &gone):
		s.dead, s.missing = true, gone.missing
	case errors.As(err, &asked):
		wait = max(wait, asked.wait)
		s.dead = wait > maxServerAsk
	}
	s.ready = time.Now().Add(wait)
}

// next returns the usable address that is ready first; the listed order decides
// between those that are ready now.
func next(sources []*source) *source {
	var best *source
	now := time.Now()
	for _, s := range sources {
		if s.dead {
			continue
		}
		if !s.ready.After(now) {
			return s
		}
		if best == nil || s.ready.Before(best.ready) {
			best = s
		}
	}
	return best
}

func sleepUntil(ctx context.Context, t time.Time) error {
	wait := time.Until(t)
	if wait <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func giveUp(sources []*source, last error) error {
	if !slices.ContainsFunc(sources, func(s *source) bool { return !s.missing }) {
		return core.Userf(last, "This file is not available at the moment. This is not a problem with your connection. Try again another day, or choose another version or model.")
	}
	if errors.Is(last, errChecksum) {
		return core.Userf(last, "The file arrived damaged, so it was not kept. Try again later.")
	}
	var asked *waitError
	if errors.As(last, &asked) && strings.HasPrefix(asked.status, "429") {
		return core.Userf(last, "The download server is busy and asked to wait. Try again in a few minutes. What has arrived so far is kept.")
	}
	return core.Userf(last, "The download did not work. Check the internet connection and try again. What has arrived so far is kept.")
}

// request asks one address for the rest of the file and appends it. All
// addresses serve the same bytes, fixed by the checksum, so a download may
// continue from another one; only position and total size are compared here.
func (f *fetcher) request(parent context.Context, address string) error {
	ctx, cancel := context.WithCancelCause(parent)
	defer cancel(nil)
	watchdog := time.AfterFunc(f.stall, func() { cancel(errStalled) })
	defer watchdog.Stop()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return &sourceError{reason: err.Error()}
	}
	if err := checkURL(req.URL); err != nil {
		return &sourceError{reason: err.Error()}
	}
	if f.size > 0 {
		req.Header.Set("Range", "bytes="+strconv.FormatInt(f.size, 10)+"-")
	}
	resp, err := f.client.Do(req)
	if err != nil {
		return transferError(ctx, err)
	}
	defer resp.Body.Close()
	if err := f.accept(resp); err != nil {
		return err
	}
	return f.receive(ctx, resp.Body, func() { watchdog.Reset(f.stall) })
}

func transferError(ctx context.Context, err error) error {
	if errors.Is(err, errInsecure) {
		return &sourceError{reason: errInsecure.Error()}
	}
	if errors.Is(context.Cause(ctx), errStalled) {
		return errStalled
	}
	return err
}

// accept decides whether the answer continues the file at the right place.
func (f *fetcher) accept(resp *http.Response) error {
	switch code := resp.StatusCode; {
	case code == http.StatusOK:
		if n := resp.ContentLength; n >= 0 && n != f.item.Bytes {
			return &sourceError{reason: fmt.Sprintf("the file there has %d bytes instead of %d", n, f.item.Bytes)}
		}
		if f.size > 0 { // the server ignored the range
			return f.restart()
		}
		return nil
	case code == http.StatusPartialContent:
		var start, end, total int64
		_, err := fmt.Sscanf(resp.Header.Get("Content-Range"), "bytes %d-%d/%d", &start, &end, &total)
		if err != nil || start != f.size || total != f.item.Bytes {
			return &sourceError{reason: fmt.Sprintf("wrong range %q", resp.Header.Get("Content-Range"))}
		}
		return nil
	case code == http.StatusTooManyRequests, code == http.StatusRequestTimeout, code >= 500:
		return &waitError{resp.Status, retryAfter(resp.Header.Get("Retry-After"), time.Now())}
	default:
		// Hugging Face answers 401 for a repository that is gone.
		missing := code == http.StatusNotFound || code == http.StatusGone || code == http.StatusUnauthorized
		return &sourceError{"server answered " + resp.Status, missing}
	}
}

// retryAfter reads seconds or a date; 0 when absent.
func retryAfter(v string, now time.Time) time.Duration {
	if secs, err := strconv.ParseInt(strings.TrimSpace(v), 10, 32); err == nil {
		return max(0, time.Duration(secs)*time.Second)
	}
	if t, err := http.ParseTime(v); err == nil {
		return max(0, t.Sub(now))
	}
	return 0
}

func (f *fetcher) receive(ctx context.Context, body io.Reader, alive func()) error {
	buf := make([]byte, 128<<10)
	for {
		n, err := body.Read(buf)
		if n > 0 {
			alive()
			if f.size+int64(n) > f.item.Bytes {
				return errors.Join(&sourceError{reason: "the file there is too long"}, f.restart())
			}
			if _, werr := f.part.Write(buf[:n]); werr != nil {
				return localError{werr}
			}
			f.hash.Write(buf[:n])
			f.size += int64(n)
			f.done(int64(n))
		}
		if err == io.EOF {
			if f.size < f.item.Bytes {
				return io.ErrUnexpectedEOF
			}
			return nil
		}
		if err != nil {
			return transferError(ctx, err)
		}
	}
}

// partSize returns how much of a file has arrived.
func partSize(path string) (int64, error) {
	st, err := os.Stat(path + store.PartSuffix)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return st.Size(), nil
}
