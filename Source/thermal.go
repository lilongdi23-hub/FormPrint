// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

func num6(x any) float64 {
	n, e := strconv.ParseFloat(str(x), 64)
	assert(e == nil && !math.IsInf(n, 0) && !math.IsNaN(n), "无法读取数值 "+str(x))
	return n
}
func thermal(m, a Obj, r Req) Obj {
	d := Obj{}
	b := beds[r.Bed]
	add := func(k string, l, h float64) {
		if first(a[k]) != "" && h >= l {
			d[k] = Obj{"v": first(a[k]), "min": l, "max": h}
		}
	}
	if first(a["nozzle_temperature_range_low"]) != "" && first(a["nozzle_temperature_range_high"]) != "" {
		for _, k := range []string{"nozzle_temperature", "nozzle_temperature_initial_layer"} {
			add(k, max(100, num6(first(a["nozzle_temperature_range_low"]))), min(300, num6(first(a["nozzle_temperature_range_high"]))))
		}
	}
	for _, k := range []string{b, b + "_initial_layer"} {
		if b != "" && first(a[k]) != "" && first(a[k]) != "0" {
			n := num6(first(a[k]))
			lim := float64(110)
			if r.Machine == "A1" {
				lim = 100
			}
			if r.Machine == "A1 mini" {
				lim = 80
			}
			add(k, max(1, n-10), min(lim, n+5))
		}
	}
	for _, k := range []string{"fan_min_speed", "fan_max_speed", "overhang_fan_speed"} {
		add(k, 0, 100)
	}
	add("close_fan_the_first_x_layers", 0, 20)
	if r.Machine != "A1" && r.Machine != "A1 mini" {
		if str(m["auxiliary_fan"]) == "1" {
			add("additional_cooling_fan_speed", 0, 100)
		}
		if str(m["support_chamber_temp_control"]) == "1" && first(a["chamber_temperatures"]) != "" {
			h := float64(0)
			if num6(first(a["chamber_temperatures"])) > 0 {
				h = 65
			}
			add("chamber_temperatures", 0, h)
		}
	}
	return d
}
func apply6(r Req, a Obj) {
	parents, ids, diffs := arr(a["inherits_group"]), arr(a["filament_settings_id"]), arr(a["different_settings_to_system"])
	for i, x := range r.Parts {
		if len(x.Tune) == 0 {
			continue
		}
		assert(len(parents) == len(r.Parts)+2 && len(diffs) == len(parents), "耗材继承信息不匹配")
		keys := []string{}
		for k, v := range x.Tune {
			vals := arr(a[k])
			assert(len(vals) > 0 && len(vals)%len(r.Parts) == 0, "耗材分组异常 "+k)
			n := len(vals) / len(r.Parts)
			for j := i * n; j < (i+1)*n; j++ {
				vals[j] = v
			}
			keys = append(keys, k)
		}
		slices.Sort(keys)
		parents[i+1] = x.Fil
		ids[i] = fmt.Sprintf("FP%d %s %s", i+1, strings.Split(x.Fil, " @")[0], r.Batch)
		diffs[i+1] = strings.Trim(str(diffs[i+1])+";"+strings.Join(keys, ";"), ";")
	}
}
func thermalCheck(r Req, a Obj) []Obj {
	result := []Obj{}
	for i, x := range r.Parts {
		vals := Obj{}
		for k, v := range x.Tune {
			list := arr(a[k])
			n := len(list) / len(r.Parts)
			assert(n > 0 && len(list)%len(r.Parts) == 0, "重载后缺少 "+k)
			for _, got := range list[i*n : (i+1)*n] {
				assert(str(got) == str(v), fmt.Sprintf("第 %d 卷 %s 重载应为 %v，实际 %v", i+1, k, v, got))
			}
			vals[k] = v
		}
		result = append(result, vals)
	}
	return result
}
