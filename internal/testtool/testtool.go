// Package testtool finds the external tools the tests run (node and the npm
// packages in tools/, tsc, ruff, javac, java, the google-java-format jar).
//
// Locally a missing tool skips its test. In CI, ORITO_REQUIRE_TOOLS=1 turns
// that skip into a failure, so a broken install can't pass as a green run.
package testtool

import (
	"os"
	"os/exec"
	"testing"
)

// RequireEnv makes a missing tool fail the test instead of skipping it.
const RequireEnv = "ORITO_REQUIRE_TOOLS"

// Find returns the path in the environment variable env, or else the
// executable name on PATH if it runs. Pass name "" for a tool that only comes
// from env.
func Find(t *testing.T, env, name string) string {
	t.Helper()
	if p := os.Getenv(env); p != "" {
		return p
	}
	if name != "" {
		// A tool on PATH must also run: macOS ships java and javac stubs that
		// exist but only print an install prompt.
		if p, err := exec.LookPath(name); err == nil && exec.Command(p, "--version").Run() == nil {
			return p
		}
	}
	missing := "set " + env + " to run"
	if name != "" {
		missing = name + " not on PATH; " + missing
	}
	Missing(t, missing)
	return ""
}

// Missing skips the test for a tool it cannot find, with a message that says
// how to provide it, or fails the test when RequireEnv is set.
func Missing(t *testing.T, msg string) {
	t.Helper()
	if os.Getenv(RequireEnv) != "" {
		t.Fatalf("%s (%s is set, so this is required)", msg, RequireEnv)
	}
	t.Skip(msg)
}
