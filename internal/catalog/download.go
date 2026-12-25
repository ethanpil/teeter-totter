package catalog

import (
	"context"
	"os"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/download"
	"github.com/ethanpil/teeter-totter/internal/store"
)

// Plan is what a download would still fetch.
type Plan struct {
	Files int
	Bytes int64 // without what an interrupted download already has
}

// Plan adds up the missing files of a choice.
func (c *Catalog) Plan(ctx context.Context, id string, ch core.Choice) (Plan, error) {
	spec, err := c.Model(id)
	if err != nil {
		return Plan{}, err
	}
	files, err := c.Missing(ctx, id, ch)
	if err != nil {
		return Plan{}, err
	}
	p := Plan{Files: len(files)}
	for _, f := range files {
		p.Bytes += f.Bytes
		if st, err := os.Stat(c.inModels(spec, f.Path) + store.PartSuffix); err == nil && st.Size() <= f.Bytes {
			p.Bytes -= st.Size()
		}
	}
	return p, nil
}

// Job describes the download of a choice for download.Manager.
func (c *Catalog) Job(id string, ch core.Choice) (download.Job, error) {
	spec, err := c.Model(id)
	if err != nil {
		return download.Job{}, err
	}
	if err := checkChoice(spec, ch); err != nil {
		return download.Job{}, err
	}
	items := func(ctx context.Context) ([]download.Item, error) {
		files, err := c.Missing(ctx, id, ch)
		var out []download.Item
		for _, f := range files {
			out = append(out, download.Item{Path: c.inModels(spec, f.Path), Bytes: f.Bytes, SHA256: f.SHA256, URLs: download.URLs(spec, f)})
		}
		return out, err
	}
	saved := func(it download.Item) error { return c.Saved(it.Path, it.SHA256) }
	return download.Job{Model: id, Choice: ch, Items: items, Saved: saved}, nil
}
