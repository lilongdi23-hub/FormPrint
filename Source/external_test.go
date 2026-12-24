// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"os"
	"testing"
)

func testFixture(t *testing.T, key string) string {
	t.Helper()
	v := os.Getenv(key)
	if v == "" {
		t.Skip("optional integration test requires " + key)
	}
	return v
}
func testRoot(t *testing.T) string { return testFixture(t, "BBL") }
func TestMissingBBL(t *testing.T) {
	mustStop7(t, func() { catalog(Req{Machine: "A1", Nozzle: "0.4"}) })
}
func TestCadIntegrity(t *testing.T) { mustStop7(t, func() { extractCAD([]byte("invalid")) }) }
func TestCadPackage(t *testing.T) {
	d := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", d)
	t.Setenv("AppData", d)
	extractCAD(read(testFixture(t, "FORMPRINT_CAD_TGZ")))
}
