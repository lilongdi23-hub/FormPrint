// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"fmt"
	"os"
	"testing"
	"time"
)

func TestProfiles9(t *testing.T) {
	for _, m := range machines9 {
		for _, n := range []string{"0.4", "0.2", "0.6", "0.8"} {
			t.Run(m+n, func(t *testing.T) {
				defer func() {
					if e := recover(); e != nil {
						t.Error(e)
					}
				}()
				r := Req{Machine: m, Nozzle: n, Bed: "Textured PEI Plate", Root: testRoot(t), Studio: os.Getenv("BAMBU"), AMS: 1}
				now := time.Now()
				a, b := r.machine()
				fil := first(a["default_filament_profile"])
				f := r.profile("filament", fil, 0)
				if !compatible(f, a) {
					t.Errorf("bad default %s", fil)
				}
				if n != "0.4" {
					return
				}
				c := catalog(r)
				fmt.Println(m, c["limit"], fil, b["outer_wall_speed"], len(c["materials"].([]Obj)), time.Since(now))
				if os.Getenv("REAL9") == "" {
					return
				}
				dir = t.TempDir()
				r.Parts = []Part{{Fil: fil, Color: "#882211", Noz: 1, Data: read(testFixture(t, "FORMPRINT_TEST_STL"))}}
				r.Changes = Obj{"enable_support": "1", "sparse_infill_pattern": "gyroid"}
				r.Preview = true
				fmt.Println("sliced", m, r.produce()["tuned"])
			})
		}
	}
}
