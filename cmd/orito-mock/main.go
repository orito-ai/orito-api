// Command orito-mock is the mock Orito server the SDKs' conformance runners
// drive. It serves the conformance cases embedded in this module, so a pinned
// version always pairs a mock with its cases.
//
//	orito-mock                       listen on a free loopback port
//	orito-mock -addr 127.0.0.1:8080  listen on a given address
//	orito-mock -cases <dir>          serve cases from a local checkout (development)
//
// Live mode runs the same runners against a real deployment: each session
// hands out the endpoints and credential of a profile instead of its own, the
// session clock starts at the current time, and the mock only compares
// outcomes. Live cases have no exchanges; they are templates over the -vars
// JSON (see conformance/README.md, "Live mode").
//
//	orito-mock -live profiles.json -vars fixtures.json      the embedded live cases
//	orito-mock -live profiles.json -cases <dir> [-vars ...]  live cases from a directory
//
// -results <file> appends one JSON line per session report to the file (the
// case and its failures), so a harness can collect outcomes in either mode.
//
// The first line on stdout is the server's base URL, for runners to read.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"

	schema "github.com/orito-ai/orito-api"
	"github.com/orito-ai/orito-api/internal/conformance"
	"github.com/orito-ai/orito-api/internal/model"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "orito-mock:", err)
		os.Exit(1)
	}
}

func run() error {
	addr := flag.String("addr", "127.0.0.1:0", "address to listen on")
	casesDir := flag.String("cases", "", "repository checkout to read conformance/cases from, instead of the embedded cases; with -live, a directory of live cases instead of the embedded conformance/live")
	live := flag.String("live", "", "profiles JSON: run live cases against the deployment it describes")
	varsFile := flag.String("vars", "", "with -live, a JSON file the live cases are rendered with")
	resultsFile := flag.String("results", "", "append one JSON line per session report to this file: the case and its failures")
	flag.Parse()

	m, err := model.Load(schema.FS())
	if err != nil {
		return err
	}
	var srv *conformance.Server
	if *live != "" {
		srv, err = liveServer(*live, *casesDir, *varsFile, m.Contract)
	} else {
		if *varsFile != "" {
			return fmt.Errorf("-vars needs -live")
		}
		var cases fs.FS = schema.Cases()
		if *casesDir != "" {
			cases = os.DirFS(*casesDir)
		}
		var loaded []*conformance.Case
		if loaded, err = conformance.LoadCases(cases); err == nil {
			srv, err = conformance.NewServer(loaded, m.Contract)
		}
	}
	if err != nil {
		return err
	}
	if *resultsFile != "" {
		f, err := os.OpenFile(*resultsFile, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
		if err != nil {
			return err
		}
		defer f.Close()
		srv.RecordResults(f)
	}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	fmt.Printf("http://%s\n", ln.Addr())
	return http.Serve(ln, srv.Handler())
}

// liveServer builds a live server from the profiles file, the live cases in
// dir (the embedded conformance/live when dir is empty), and the variables
// they are rendered with.
func liveServer(profilesFile, dir, varsFile string, contract *model.Contract) (*conformance.Server, error) {
	var live fs.FS
	if dir != "" {
		live = os.DirFS(dir)
	} else {
		sub, err := fs.Sub(schema.LiveCases(), "conformance/live")
		if err != nil {
			return nil, err
		}
		live = sub
	}
	b, err := os.ReadFile(profilesFile)
	if err != nil {
		return nil, err
	}
	profiles, err := conformance.ParseProfiles(b)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", profilesFile, err)
	}
	var vars any = map[string]any{}
	if varsFile != "" {
		vb, err := os.ReadFile(varsFile)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(vb, &vars); err != nil {
			return nil, fmt.Errorf("%s: %w", varsFile, err)
		}
	}
	cases, err := conformance.LoadLiveCases(live, vars)
	if err != nil {
		return nil, err
	}
	return conformance.NewLiveServer(cases, contract, profiles)
}
