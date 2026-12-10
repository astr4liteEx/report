// report-migrate-v3 converts one explicitly identified legacy capture.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/astr4liteEx/report/internal/legacyv3"
)

func readLimited(name string, max int64) ([]byte, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, fmt.Errorf("%s exceeds %d bytes", name, max)
	}
	return b, nil
}

func run(args []string) error {
	flags := flag.NewFlagSet("report-migrate-v3", flag.ContinueOnError)
	inputName := flags.String("input", "", "original legacy capture (never modified)")
	manifestName := flags.String("manifest", "", "trusted provenance manifest")
	schemas := flags.String("shared-schemas", "", "directory containing the reviewed chainkit schemas")
	outputName := flags.String("output", "", "new output path (must not exist)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *inputName == "" || *manifestName == "" || *schemas == "" || *outputName == "" || flags.NArg() != 0 {
		return fmt.Errorf("require --input, --manifest, --shared-schemas and --output")
	}
	manifestBytes, err := readLimited(*manifestName, 8<<20)
	if err != nil {
		return fmt.Errorf("read manifest: %w", err)
	}
	manifest, err := legacyv3.ParseManifest(manifestBytes)
	if err != nil {
		return fmt.Errorf("parse manifest: %w", err)
	}
	input, err := readLimited(*inputName, legacyv3.MaxCapture)
	if err != nil {
		return fmt.Errorf("read capture: %w", err)
	}
	output, err := legacyv3.Convert(input, manifest, *schemas)
	if err != nil {
		return fmt.Errorf("refusing migration: %w", err)
	}

	// Finish a private file first, then link it without ever overwriting a
	// previous output (including the input, its hard links, or a symlink).
	f, err := os.CreateTemp(filepath.Dir(*outputName), ".report-migrate-v3-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(output); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Link(f.Name(), *outputName); err != nil {
		return fmt.Errorf("publish new output without overwriting: %w", err)
	}
	return nil
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
