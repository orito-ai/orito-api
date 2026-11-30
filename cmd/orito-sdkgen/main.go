// Command orito-sdkgen generates the internal, mechanical layer of an Orito
// SDK from the schema embedded in this module.
//
//	orito-sdkgen -lang <lang> -out <sdk root>          write the generated files
//	orito-sdkgen -lang <lang> -out <sdk root> -check   fail if any is out of date
//	orito-sdkgen -schema <dir> ...                     use a local schema checkout
//
// <lang> is go, typescript, python or java.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"

	schema "github.com/orito-ai/orito-api"
	"github.com/orito-ai/orito-api/internal/lang/golang"
	"github.com/orito-ai/orito-api/internal/lang/java"
	"github.com/orito-ai/orito-api/internal/lang/python"
	"github.com/orito-ai/orito-api/internal/lang/typescript"
	"github.com/orito-ai/orito-api/internal/model"
)

var generators = map[string]func(*model.Model) (map[string][]byte, error){
	"go":         golang.Generate,
	"java":       java.Generate,
	"python":     python.Generate,
	"typescript": typescript.Generate,
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "orito-sdkgen:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet("orito-sdkgen", flag.ContinueOnError)
	lang := flags.String("lang", "", "language to generate: go, typescript, python, java")
	out := flags.String("out", "", "SDK repository root to write into")
	check := flags.Bool("check", false, "write nothing; fail if a generated file is missing or differs")
	schemaDir := flags.String("schema", "", "schema directory to use instead of the embedded one (development)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	gen, ok := generators[*lang]
	if !ok {
		return fmt.Errorf("-lang %q: want go, typescript, python or java", *lang)
	}
	if *out == "" {
		return errors.New("-out is required")
	}

	var fsys fs.FS = schema.FS()
	if *schemaDir != "" {
		fsys = os.DirFS(*schemaDir)
	}
	m, err := model.Load(fsys)
	if err != nil {
		return err
	}
	files, err := gen(m)
	if err != nil {
		return err
	}

	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)

	var stale []string
	for _, p := range paths {
		dst := filepath.Join(*out, filepath.FromSlash(p))
		if *check {
			cur, err := os.ReadFile(dst)
			if err != nil || !bytes.Equal(cur, files[p]) {
				stale = append(stale, p)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, files[p], 0o644); err != nil {
			return err
		}
	}
	if len(stale) > 0 {
		return fmt.Errorf("generated files are out of date; run the SDK's generate target:\n  %s", joinLines(stale))
	}
	return nil
}

func joinLines(xs []string) string {
	var b bytes.Buffer
	for i, x := range xs {
		if i > 0 {
			b.WriteString("\n  ")
		}
		b.WriteString(x)
	}
	return b.String()
}
