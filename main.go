package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/stephenc-ori/toml-get/tomlget"
)

func main() {
	var (
		inputFile    = flag.String("f", "", "input TOML `file` (default: stdin)")
		outputFormat = flag.String("o", tomlget.FormatRaw, "output `format`: raw|toml|json")
	)

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: toml-get [flags] <path> [path...]\n\n")
		fmt.Fprintf(os.Stderr, "Extract a value from TOML. Multiple paths are tried in order; first match wins.\n\n")
		fmt.Fprintf(os.Stderr, "Path syntax:\n")
		fmt.Fprintf(os.Stderr, "  .            entire document\n")
		fmt.Fprintf(os.Stderr, "  key          top-level key\n")
		fmt.Fprintf(os.Stderr, "  a.b.c        nested keys\n")
		fmt.Fprintf(os.Stderr, "  a[0].b       array index\n\n")
		fmt.Fprintf(os.Stderr, "Flags:\n")
		flag.PrintDefaults()
	}

	flag.Parse()

	paths := flag.Args()
	if len(paths) == 0 {
		fmt.Fprintln(os.Stderr, "error: at least one path required")
		flag.Usage()
		os.Exit(2)
	}

	if err := run(paths, *inputFile, *outputFormat); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run(paths []string, inputFile, outputFormat string) (err error) {
	input := os.Stdin

	if inputFile != "" {
		var f *os.File

		f, err = os.Open(inputFile)
		if err != nil {
			return fmt.Errorf("open %q: %w", inputFile, err)
		}

		defer func() {
			if cerr := f.Close(); cerr != nil && err == nil {
				err = cerr
			}
		}()

		input = f
	}

	data, err := tomlget.Parse(input)
	if err != nil {
		return err
	}

	val, ok := tomlget.GetFirst(data, paths)
	if !ok {
		return fmt.Errorf("no match for path(s): %v", paths)
	}

	out, err := tomlget.Format(val, outputFormat)
	if err != nil {
		return err
	}

	fmt.Println(out)

	return nil
}
