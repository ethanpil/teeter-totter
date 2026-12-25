// Command mirror keeps copies of the model files in a release of our own, where
// the app finds them when Hugging Face does not answer. The catalog says which
// files belong there: every file with a "mirror" name. Files in the release are
// never replaced or removed, because released versions of the app rely on them.
//
//	go run ./tools/mirror            # prints what is missing, changes nothing
//	go run ./tools/mirror -upload    # adds what is missing; needs gh
//	go run ./tools/mirror -check     # asks for every file as the app does
//
// docs/MODELS.md explains how to add a model.
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

func main() {
	log.SetFlags(0)
	root := flag.String("root", ".", "folder of the project")
	python := flag.String("python", "python3", "Python with the packages of tools/convert/requirements.txt")
	upload := flag.Bool("upload", false, "add the missing files to the release")
	check := flag.Bool("check", false, "ask for every file as the app does")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *root, *python, *upload, *check); err != nil {
		stop()
		log.Fatal(err)
	}
}

func run(ctx context.Context, root, python string, upload, check bool) error {
	if upload && check {
		return errors.New("use -upload or -check, not both")
	}
	list, err := readInventory(root)
	if err != nil {
		return err
	}
	m := &mirror{
		inventory: list, out: os.Stdout, github: newGitHub(), fetch: fetch,
		convert: converter{folder: filepath.Join(root, "tools/convert"), python: python}.run,
		waits:   []time.Duration{time.Minute, 5 * time.Minute, 20 * time.Minute, 40 * time.Minute},
	}
	if check {
		return checkPublic(ctx, os.Stdout, list.assets, []time.Duration{5 * time.Second, 15 * time.Second, time.Minute})
	}
	p, err := m.plan(ctx)
	if err != nil {
		return err
	}
	m.print(p)
	if !upload {
		return nil
	}
	return m.apply(ctx, p)
}
