// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
)

func sharedKeys(r Req) []string {
	b := beds[r.Bed]
	return []string{b + "_initial_layer", b, "additional_cooling_fan_speed"}
}
func (r Req) common(m Obj) Obj {
	out := Obj{}
	if len(r.Parts) < 2 {
		return out
	}
	mixed := r.Parts[len(r.Parts)-1].Interface
	hasPLA, hasPETG := false, false
	for _, x := range r.Parts {
		a := r.profile("filament", x.Fil, 0)
		if first(a["filament_type"]) == "PETG" {
			hasPETG = true
		}
		if first(a["filament_type"]) == "PLA" {
			hasPLA = true
		}
	}
	for _, k := range sharedKeys(r) {
		fan := k == "additional_cooling_fan_speed"
		if fan && (!mixed || str(m["auxiliary_fan"]) != "1") {
			continue
		}
		common := ""
		lo, hi := 0., 110.
		for _, x := range r.Parts {
			a := r.profile("filament", x.Fil, 0)
			field, ok := thermal(m, a, r)[k].(Obj)
			assert(ok, "没有可用的热床或辅助风扇预设，请核对打印板")
			if x.Interface && !fan {
				continue
			}
			lo = math.Max(lo, field["min"].(float64))
			hi = math.Min(hi, field["max"].(float64))
			if fan {
				continue
			}
			if common == "" {
				common = str(field["v"])
			}
		}
		if mixed && hasPLA && !fan {
			hi = math.Min(hi, 60)
		}
		assert(lo <= hi, "主体耗材的热床窗口没有交集，请换板或分盘")
		if fan {
			n := 100.
			for _, x := range r.Parts {
				n = math.Min(n, num6(first(r.profile("filament", x.Fil, 0)[k])))
			}
			common = str(int(n))
		}
		if mixed && hasPLA && hasPETG && !fan && (r.Bed == "Textured PEI Plate" || r.Bed == "High Temp Plate") && lo <= 60 && hi >= 60 {
			common = "60"
		}
		if r.Parts[0].Tune[k] != nil {
			common = str(r.Parts[0].Tune[k])
		}
		n := num6(common)
		assert(n >= lo && n <= hi && common == str(int(n)), fmt.Sprintf("共享参数 %s 应为 %.0f 至 %.0f。含 PLA 的异料组合保守限制板温不高于 60°C，建议改用同材支撑。", k, lo, hi))
		for i, x := range r.Parts {
			if x.Tune == nil {
				r.Parts[i].Tune = Obj{}
			}
			if v, ok := x.Tune[k]; ok {
				assert(str(v) == common, "不同卷的共享参数冲突 "+k)
			}
			r.Parts[i].Tune[k] = common
		}
		out[k] = common
	}
	return out
}
func inspectBed(path string, firstLayer, later string) []int {
	f, e := os.Open(path)
	must(e)
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 65536), 8<<20)
	var vals []int
	for sc.Scan() {
		line := strings.TrimSpace(strings.SplitN(sc.Text(), ";", 2)[0])
		if !strings.HasPrefix(line, "M140 ") && !strings.HasPrefix(line, "M190 ") {
			continue
		}
		for _, p := range strings.Fields(line)[1:] {
			if len(p) < 2 || (p[0] != 'S' && p[0] != 'R') {
				continue
			}
			n, e := strconv.ParseFloat(p[1:], 64)
			must(e)
			if n == 0 {
				continue
			}
			assert(n == num6(firstLayer) || n == num6(later), fmt.Sprintf("试切热床指令 %.1f°C 与设定不一致，暂停导出", n))
			if !slices.Contains(vals, int(n)) {
				vals = append(vals, int(n))
			}
		}
	}
	must(sc.Err())
	assert(len(vals) > 0 && vals[0] == int(num6(firstLayer)) && slices.Contains(vals, int(num6(later))), "无法确认首层或后续热床指令，暂停输出")
	return vals
}
