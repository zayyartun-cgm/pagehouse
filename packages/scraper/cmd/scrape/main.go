// Command scrape tries a source without running the whole stack.
//
//	scrape sources
//	scrape info <novel-url>
//	scrape chapter <novel-url> [-i N]
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"

	"pagehouse/scraper"
	_ "pagehouse/scraper/sources/all"
)

const usage = "usage: scrape sources | info <url> | chapter <url> [-i N]"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout, scraper.NewClient()); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out io.Writer, client *scraper.Client) error {
	if len(args) < 1 {
		return errors.New(usage)
	}

	switch args[0] {
	case "sources":
		type row struct {
			Name     string   `json:"name"`
			Language string   `json:"language"`
			BaseURLs []string `json:"base_urls"`
			Search   bool     `json:"supports_search"`
		}
		rows := []row{}
		for _, s := range scraper.All() {
			i := s.Info()
			rows = append(rows, row{i.Name, i.Language, i.BaseURLs, scraper.SupportsSearch(s)})
		}
		return printJSON(out, rows)

	case "info", "chapter":
		fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		index := fs.Int("i", 1, "chapter index (chapter command)")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() != 1 {
			return fmt.Errorf("usage: scrape %s <novel-url>", args[0])
		}
		url := fs.Arg(0)
		src, err := scraper.Get(url)
		if err != nil {
			return err
		}
		novel, err := scraper.FetchNovel(ctx, client, src, url)
		if err != nil {
			return err
		}
		if args[0] == "info" {
			return printJSON(out, novel)
		}
		for _, ref := range novel.Chapters {
			if ref.Index == *index {
				ch, err := scraper.FetchChapter(ctx, client, src, ref)
				if err != nil {
					return err
				}
				return printJSON(out, ch)
			}
		}
		return fmt.Errorf("chapter %d not found (%d chapters)", *index, len(novel.Chapters))
	}
	return fmt.Errorf("unknown command %q\n%s", args[0], usage)
}

func printJSON(out io.Writer, v any) error {
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
