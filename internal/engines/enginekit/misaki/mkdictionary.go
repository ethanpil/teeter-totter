//go:build ignore

// Command mkdictionary writes data/en-us.txt.gz and data/en-gb.txt.gz.
//
//	go run mkdictionary.go -misaki <dir> -cmu <file>
//
// -misaki is misaki/data of github.com/hexgrad/misaki at commit
// fba1236595f2d2bf21d414ba6e57d25256afada3, -cmu is g2p/cmu_misaki_us.json of
// huggingface.co/KittenML/kitten-tts-2-nano. Both are under Apache 2.0.
package main

import (
	"compress/gzip"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func main() {
	log.SetFlags(0)
	misaki := flag.String("misaki", "", "folder with us_gold.json, us_silver.json, gb_gold.json and gb_silver.json")
	cmu := flag.String("cmu", "", "cmu_misaki_us.json")
	flag.Parse()
	for _, accent := range []struct{ out, prefix, extra string }{
		{"en-us", "us", *cmu},
		{"en-gb", "gb", ""},
	} {
		files := []string{
			filepath.Join(*misaki, accent.prefix+"_gold.json"),
			filepath.Join(*misaki, accent.prefix+"_silver.json"),
		}
		if accent.extra != "" {
			files = append(files, accent.extra)
		}
		if err := write(filepath.Join("data", accent.out+".txt.gz"), files); err != nil {
			log.Fatal(err)
		}
	}
}

func write(out string, files []string) error {
	words := map[string][]string{} // word -> one column per file
	for col, name := range files {
		data, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		var entries map[string]any
		if err := json.Unmarshal(data, &entries); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		for word, v := range entries {
			if words[word] == nil {
				words[word] = make([]string, len(files))
			}
			words[word][col] = column(v)
		}
	}
	f, err := os.Create(out)
	if err != nil {
		return err
	}
	defer f.Close()
	z, err := gzip.NewWriterLevel(f, gzip.BestCompression)
	if err != nil {
		return err
	}
	for _, word := range slices.Sorted(maps.Keys(words)) {
		line := strings.TrimRight(word+"\t"+strings.Join(words[word], "\t"), "\t")
		if _, err := fmt.Fprintln(z, line); err != nil {
			return err
		}
	}
	if err := z.Close(); err != nil {
		return err
	}
	return f.Close()
}

// column writes the sounds of one word, or "ROLE=sounds ROLE=sounds" for a word
// that is said in several ways.
func column(v any) string {
	roles, several := v.(map[string]any)
	if !several {
		return v.(string)
	}
	var parts []string
	for _, role := range slices.Sorted(maps.Keys(roles)) {
		sounds, _ := roles[role].(string) // null means "as DEFAULT"
		parts = append(parts, role+"="+sounds)
	}
	return strings.Join(parts, " ")
}
