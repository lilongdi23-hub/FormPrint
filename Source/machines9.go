// SPDX-License-Identifier: AGPL-3.0-only
package main

import "strings"

var machines9 = []string{"X2D", "A1 mini", "A1", "P1S", "P1P", "P2S", "X1 Carbon", "X1", "X1E", "H2S"}

func countSingle9(r Req) bool {
	if r.AMS < 0 || r.AMS > 2 || r.Machine == "A1" && r.AMS > 1 {
		return false
	}
	for _, x := range r.Parts {
		if x.Noz != 1 || x.Interface {
			return false
		}
	}
	return len(r.Parts) <= max(1, 4*r.AMS)
}
func size9(m Obj, name string) [3]float64 {
	var w, d float64
	for _, v := range arr(m["printable_area"]) {
		a, b, ok := strings.Cut(strings.TrimSpace(str(v)), "x")
		assert(ok, "板范围")
		x, y := num6(a), num6(b)
		w = max(w, x)
		d = max(d, y)
	}
	h := num6(m["printable_height"])
	if name == "X2D" {
		h = min(h, 260)
	}
	assert(w > 0 && d > 0 && h > 0, "未识别打印范围")
	return [3]float64{w, d, h}
}
