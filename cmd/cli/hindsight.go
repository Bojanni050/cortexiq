package main

import (
	"archive/zip"
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"

	"github.com/Bojanni050/cortexiq/internal/hindsight"
	"github.com/urfave/cli/v3"
)

// printTagCounts lists the archive's tags, most used first.
func printTagCounts(z *zip.Reader) error {
	counts, err := hindsight.TagCounts(z)
	if err != nil {
		return err
	}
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
	return nil
}

// hindsightConvertCmd turns a Hindsight bank archive into an import file. It
// needs no database, so it runs on any machine that has the archive.
func hindsightConvertCmd(_ context.Context, cmd *cli.Command) error {
	if cmd.Args().Len() == 0 {
		return fmt.Errorf("archive argument is required (the zip from hindsight-admin export-bank)")
	}
	z, err := zip.OpenReader(cmd.Args().First())
	if err != nil {
		return err
	}
	defer z.Close()

	if cmd.Bool("list-tags") {
		return printTagCounts(&z.Reader)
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
	st, err := hindsight.Convert(&z.Reader, bw, hindsight.Options{
		Namespace:    cmd.String("namespace"),
		Observations: cmd.Bool("observations"),
		Routes:       routes,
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
