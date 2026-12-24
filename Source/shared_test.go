// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"os"
	"path/filepath"
	"testing"
)

func mustStop7(t *testing.T, f func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatal("expected rejection")
		}
	}()
	f()
}
func TestDualBed(t *testing.T) {
	a := "Bambu PLA Basic @BBL X2D 0.4 nozzle"
	b := "Bambu PETG HF @BBL X2D 0.4 nozzle"
	r := Req{Machine: "X2D", Bed: "Textured PEI Plate", Nozzle: "0.4", Root: testRoot(t)}
	m, _ := r.machine()
	pair := func(x, y string) {
		r.Parts = []Part{{Fil: x, Noz: 1, Tune: Obj{}}, {Fil: y, Noz: 2, Interface: true, Tune: Obj{}}}
	}
	pair(a, b)
	r.common(m)
	for _, p := range r.Parts {
		if p.Tune["textured_plate_temp"] != "60" || p.Tune["textured_plate_temp_initial_layer"] != "60" || p.Tune["additional_cooling_fan_speed"] != "0" {
			t.Fatal(p.Tune)
		}
	}
	pair(b, a)
	if r.common(m)["textured_plate_temp"] != "60" {
		t.Fatal("reverse")
	}
	for _, n := range []string{"700", "400", "70", "-1", "55.5"} {
		pair(a, b)
		r.Parts[0].Tune["textured_plate_temp"] = n
		mustStop7(t, func() { r.common(m) })
	}
	pair(a, b)
	r.Parts[1].Tune["textured_plate_temp"] = "70"
	mustStop7(t, func() { r.common(m) })
}
func TestGcodeBed(t *testing.T) {
	file := filepath.Join(t.TempDir(), "job.gcode")
	must(os.WriteFile(file, []byte(";M140 S70\n  M190 S55; wait\nM140 S50\nM140 S0\n"), 0600))
	if len(inspectBed(file, "55", "50")) != 2 {
		t.Fatal("missing temperature")
	}
	mustStop7(t, func() { inspectBed(file, "55", "55") })
}
