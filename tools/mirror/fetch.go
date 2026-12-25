package main

import (
	"context"
	"errors"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/download"
	"github.com/ethanpil/teeter-totter/internal/sysinfo"
)

// fetch downloads and verifies files in the same way as the app does.
func fetch(ctx context.Context, items []download.Item) error {
	final := make(chan core.DownloadUpdate, 1)
	m := download.New(func(u core.DownloadUpdate) {
		if u.State != "running" && u.State != "verifying" {
			final <- u
		}
	}, sysinfo.FreeDisk)
	defer m.Close()
	err := m.Start(download.Job{
		Items: func(context.Context) ([]download.Item, error) { return items, nil },
		Saved: func(download.Item) error { return nil },
	})
	if err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case u := <-final:
		if u.State != "done" {
			return errors.New(u.Error)
		}
		return nil
	}
}
