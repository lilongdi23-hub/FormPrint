// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

func TestOfflineCatalog(t *testing.T) {
	for _, id := range []string{"X2D", "A1 mini"} {
		for _, size := range []string{"0.2", "0.4", "0.6", "0.8"} {
			r := Req{Root: testRoot(t), Machine: id, Nozzle: size, Bed: "Textured PEI Plate"}
			a := catalog(r)
			if len(a["materials"].([]Obj)) == 0 || a["default"] == "" {
				t.Fatal(id, size)
			}
		}
	}
}
func Test3MFAssembly(t *testing.T) {
	var data bytes.Buffer
	z := zip.NewWriter(&data)
	w, e := z.Create("3D/3dmodel.model")
	must(e)
	_, e = w.Write([]byte(`<model unit="inch"><resources><object id="1"><mesh><vertices><vertex x="0" y="0" z="0"/><vertex x="1" y="0" z="0"/><vertex x="0" y="1" z="0"/></vertices><triangles><triangle v1="0" v2="1" v3="2"/></triangles></mesh></object><object id="2"><components><component objectid="1" transform="1 0 0 0 1 0 0 0 1 2 0 0"/></components></object></resources><build><item objectid="2" transform="0 1 0 -1 0 0 0 0 1 1 0 0"/></build></model>`))
	must(e)
	must(z.Close())
	ret := load3MF(data.Bytes(), 0)["meshes"].([]Obj)[0]["points"].([]byte)
	for i, x := range []float32{25.4, 50.8, 0, 25.4, 76.2, 0, 0, 50.8, 0} {
		if math.Float32frombits(binary.LittleEndian.Uint32(ret[4*i:])) != x {
			t.Fatal("transform", i)
		}
	}
}
