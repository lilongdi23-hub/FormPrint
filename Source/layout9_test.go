// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"testing"
)

func TestLayout9(t *testing.T) {
	r := Req{Machine: "X2D", Bed: "Textured PEI Plate", Root: testRoot(t), Nozzle: "0.4", Studio: os.Getenv("BAMBU"), Options9: options9{Limit: 8, Tilt: true, Gap: 12}}
	a := begin9(read(testFixture(t, "FORMPRINT_TEST_3MF")), r)
	r.ID = str(a["id"])
	if len(current9.list) != 8 {
		t.Fatal(a)
	}
	for i, c := range current9.list {
		data, _ := current9.build(c)
		z, e := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		must(e)
		if len(z.File) != len(current9.z.File) {
			t.Fatal("zip entries changed")
		}
		if os.Getenv("REAL9") == "" {
			continue
		}
		func() {
			defer func() {
				if x := recover(); x != nil {
					t.Errorf("trial %d %v", i, x)
				}
			}()
			r.Plate = i
			v := trial9(r)
			delete(v, "image")
			fmt.Println(v)
			if i == 1 {
				dir = t.TempDir()
				r.Open = true
				path := trial9(r)["path"].(string)
				r.Open = false
				if !bytes.Equal(read(path), data) {
					t.Fatal("mismatch")
				}
			}
		}()
	}
}
