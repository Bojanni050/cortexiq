package main

import (
	"archive/zip"
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Bojanni050/cortexiq/internal/hindsight"
	"github.com/urfave/cli/v3"
)

// hindsightSource is one of the two inputs: a bank archive or a JSON list.
type hindsightSource struct {
	tagCounts func() (map[string]int, error)
	convert   func(io.Writer, hindsight.Options) (hindsight.Stats, error)
	close     func() error
}

// openHindsight picks the reader by extension: .json is a flat list of memory
// units, anything else the zip from hindsight-admin export-bank.
func openHindsight(path string) (hindsightSource, error) {
	if strings.EqualFold(filepath.Ext(path), ".json") {
		f, err := os.Open(path)
		if err != nil {
			return hindsightSource{}, err
		}
		return hindsightSource{
			tagCounts: func() (map[string]int, error) { return hindsight.ListTagCounts(f) },
			convert: func(w io.Writer, o hindsight.Options) (hindsight.Stats, error) {
				return hindsight.ConvertList(f, w, o)
			},
			close: f.Close,
		}, nil
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		return hindsightSource{}, err
	}
	return hindsightSource{
		tagCounts: func() (map[string]int, error) { return hindsight.TagCounts(&z.Reader) },
		convert: func(w io.Writer, o hindsight.Options) (hindsight.Stats, error) {
			return hindsight.Convert(&z.Reader, w, o)
		},
		close: z.Close,
	}, nil
}

// printTagCounts lists the tags, most used first.
func printTagCounts(counts map[string]int) {
	names := make([]string, 0, len(counts))
	for t := range counts {
		names = append(names, t)
	}
	sort.Slice(names, func(i, j int) bool {
		if counts[names[i]] != counts[names[j]] {
			return counts[names[i]] > counts[names[j]]
		}
		return names[i] < names[j]
	})
	for _, t := range names {
		fmt.Printf("%6d  %s\n", counts[t], t)
	}
}

// hindsightConvertCmd turns Hindsight memories into an import file. It
// needs no database, so it runs on any machine that has the archive.
func hindsightConvertCmd(_ context.Context, cmd *cli.Command) error {
	if cmd.Args().Len() == 0 {
		return fmt.Errorf("input argument is required: the zip from hindsight-admin export-bank, or a .json list of memories")
	}
	src, err := openHindsight(cmd.Args().First())
	if err != nil {
		return err
	}
	defer src.close()

	if cmd.Bool("list-tags") {
		counts, err := src.tagCounts()
		if err != nil {
			return err
		}
		printTagCounts(counts)
		return nil
	}
	if cmd.String("namespace") == "" {
		return fmt.Errorf("--namespace is required")
	}
	var routes []hindsight.Route
	for _, s := range cmd.StringSlice("split") {
		r, err := hindsight.ParseRoute(s)
		if err != nil {
			return err
		}
		routes = append(routes, r)
	}

	var out io.Writer = os.Stdout
	if path := cmd.String("output"); path != "" && path != "-" {
		f, err := os.Create(path)
		if err != nil {
			return err
		}
		defer f.Close()
		out = f
	}
	bw := bufio.NewWriter(out)
	st, err := src.convert(bw, hindsight.Options{
		Namespace:    cmd.String("namespace"),
		Observations: cmd.Bool("observations"),
		Routes:       routes,
		Strip:        cmd.StringSlice("strip"),
		Last:         cmd.StringSlice("last"),
	})
	if err != nil {
		return err
	}
	if err := bw.Flush(); err != nil {
		return err
	}
	// The summary goes to stderr so stdout stays a clean data stream.
	enc := json.NewEncoder(os.Stderr)
	enc.SetIndent("", "  ")
	return enc.Encode(st)
}
