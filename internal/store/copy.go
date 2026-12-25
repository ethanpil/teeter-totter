package store

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
)

// PartSuffix marks an unfinished download beside its final place.
const PartSuffix = ".part"

// CopyFile copies a file through a temporary one, so that to is complete or
// absent. progress may be nil and gets the size of each piece.
func CopyFile(ctx context.Context, from, to string, progress func(n int)) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(to), ".tmp-*")
	if err != nil {
		return err
	}
	err = copyPieces(ctx, tmp, in, progress)
	if err == nil {
		err = tmp.Chmod(0o644)
	}
	if err == nil {
		err = tmp.Sync()
	}
	err = errors.Join(err, tmp.Close())
	if err == nil {
		err = Rename(tmp.Name(), to)
	}
	if err != nil {
		os.Remove(tmp.Name())
	}
	return err
}

func copyPieces(ctx context.Context, out io.Writer, in io.Reader, progress func(n int)) error {
	buf := make([]byte, 1<<20)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := in.Read(buf)
		if n > 0 {
			if _, werr := out.Write(buf[:n]); werr != nil {
				return werr
			}
			if progress != nil {
				progress(n)
			}
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// SameFile reports whether two paths lead to one file or folder that exists.
func SameFile(a, b string) bool {
	x, errX := os.Stat(a)
	y, errY := os.Stat(b)
	return errX == nil && errY == nil && os.SameFile(x, y)
}
