// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type options9 struct {
	Protect, LockPart                int
	Limit                            int
	Fixed, Tilt, Separate, LockTower bool
	Gap                              float64
}
type box9 struct {
	lo, hi [3]float64
	n      int
}

func (b *box9) add(p [3]float64) {
	if b.n == 0 {
		b.lo = p
		b.hi = p
	}
	for i, x := range p {
		b.lo[i] = min(b.lo[i], x)
		b.hi[i] = max(b.hi[i], x)
	}
	b.n++
}
func (b box9) dim(i int) float64 { return b.hi[i] - b.lo[i] }
func point9(m matrix, p [3]float64) (v [3]float64) {
	for i := range v {
		v[i] = m[3][i] + p[0]*m[0][i] + p[1]*m[1][i] + p[2]*m[2][i]
	}
	return
}

type choice9 struct {
	name       string
	xml        []byte
	tower      [2]int
	h, slender float64
	sum        [32]byte
	result     Obj
}
type batch9 struct {
	token                        string
	z                            *zip.Reader
	cfg                          Obj
	machine, bed, studio, report string
	size                         [3]float64
	list                         []*choice9
}

var current9 *batch9
var item9 = regexp.MustCompile(`<item\s[^>]*>`)
var comp9 = regexp.MustCompile(`<component\s[^>]*>`)

func replace9(b []byte, re *regexp.Regexp, ms []matrix) []byte {
	i := 0
	b = re.ReplaceAllFunc(b, func(line []byte) []byte {
		assert(i < len(ms), "装配数量不符")
		var fields []string
		for _, row := range ms[i] {
			for _, v := range row {
				fields = append(fields, fmt.Sprintf("%.10f", v))
			}
		}
		i++
		l, h := attr7(line, "transform")
		assert(l >= 0, "缺少位置矩阵")
		return []byte(string(line[:l]) + strings.Join(fields, " ") + string(line[h:]))
	})
	assert(i == len(ms), "未找到完整位置矩阵")
	return b
}
func yaw9(yaw, pitch int) matrix {
	a := float64(yaw) * math.Pi / 180
	b := float64(pitch) * math.Pi / 180
	x, y := math.Cos(a), math.Sin(a)
	u, v := math.Cos(b), math.Sin(b)
	return matrix{{1, 0, 0}, {0, u, v}, {0, -v, u}}.combine(matrix{{x, y, 0}, {-y, x, 0}, {0, 0, 1}})
}
func begin9(data []byte, r Req) Obj {
	o := r.Options9
	assert(o.Limit == 3 || o.Limit == 8 || o.Limit == 20, "请选择试切档位")
	if o.Gap == 0 {
		o.Gap = 12
	}
	assert(o.Gap >= 6 && o.Gap <= 50, "间距须在 6 至 50 mm")
	z, e := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	must(e)
	m, _ := r.machine()
	s := &batch9{token: rand.Text(), z: z, bed: r.Bed, machine: r.Machine, studio: r.Studio, size: size9(m, r.Machine), report: r.Report}
	files := map[string]*zip.File{}
	for _, f := range z.File {
		files[member(f.Name)] = f
	}
	fetch := func(name string) []byte {
		f := files[member(name)]
		assert(f != nil, "缺少 "+name)
		return read7(f, 24<<20)
	}
	must(json.Unmarshal(bytes.TrimPrefix(fetch(config7), []byte{239, 187, 191}), &s.cfg))
	assert(s.cfg["print_sequence"] == "by layer", "仅支持逐层打印。逐件打印需要独立的工具头间隙校核")
	root := fetch("3D/3dmodel.model")
	var doc doc3
	must(xml.Unmarshal(root, &doc))
	assert(len(doc.Items) == 1 && len(doc.Objects) == 1 && len(doc.Objects[0].Kids) > 0 && units(doc.Unit) == 1, "仅支持单盘、毫米单位、一个装配的 Studio 工程")
	orig := transform(doc.Items[0].T, 1)
	kids := doc.Objects[0].Kids
	type group struct {
		pts [][3]float64
		m   matrix
	}
	groups := make([]group, len(kids))
	for i, k := range kids {
		f := files[member(k.Path)]
		assert(f != nil, "缺少子网格")
		var cross cross7
		on := false
		walk7(f, func(line []byte) {
			b := bytes.TrimSpace(line)
			if bytes.HasPrefix(b, []byte("<object ")) {
				on = index7(b, "id") == k.ID
			}
			if on && bytes.HasPrefix(b, []byte("<vertex ")) {
				cross.vertex(b)
			}
		})
		assert(!cross.disabled && len(cross.pts) > 2, "未识别部件坐标")
		groups[i] = group{cross.pts, transform(k.T, 1)}
	}
	if r.Machine == "X2D" && strings.Contains(str(s.cfg["filament_map"]), "2") {
		s.size[2] = 256
	}
	W, D := s.size[0], s.size[1]
	multi := len(arr(s.cfg["filament_colour"])) > 1 && str(s.cfg["enable_prime_tower"]) == "1"
	separate := o.Separate && len(groups) > 1
	assert(!o.Separate || separate, "独立分件需至少两个分色部件，单体请取消此选项")
	var names []string
	seen := map[[32]byte]bool{}
	add := func(label string, doc []byte, tower [2]int, b box9) {
		if len(s.list) >= o.Limit {
			return
		}
		key := sha256.Sum256([]byte(fmt.Sprint(string(doc), tower)))
		if seen[key] {
			return
		}
		seen[key] = true
		s.list = append(s.list, &choice9{name: label, xml: doc, tower: tower, h: b.dim(2), slender: b.dim(2) / max(0.01, min(b.dim(0), b.dim(1)))})
		names = append(names, label)
	}
	type angle struct{ z, x int }
	angles := []angle{{0, 0}}
	if !o.Fixed {
		if o.Tilt {
			angles = append(angles, angle{0, 90}, angle{0, 15}, angle{0, -90}, angle{0, 270}, angle{0, -270}, angle{0, 30}, angle{0, -15}, angle{0, 180})
		}
		for _, v := range []int{90, 45, 180, 270, 135, 315, 225, 30, 60, 120, 150, 210, 240, 300, 330, 15, 75, 105, 165, 195} {
			angles = append(angles, angle{v, 0})
		}
	}
	for j, a := range angles {
		if len(s.list) >= o.Limit {
			break
		}
		rot := yaw9(a.z, a.x)
		axis := "X"
		deg := a.x
		if a.x == 270 || a.x == -270 {
			axis = "Y"
			deg = a.x / 3
			rot = yaw9(-90, 0).combine(yaw9(0, deg)).combine(yaw9(90, 0))
		}
		if o.Protect != 0 {
			assert(o.Protect >= -3 && o.Protect <= 3, "无效外观面")
			sign := 1
			if o.Protect < 0 {
				sign = -1
			}
			if rot[o.Protect*sign-1][2]*float64(sign) < -0.001 {
				continue
			}
		}
		base := orig.combine(rot)
		var b box9
		var child []matrix
		var boxes []box9
		for gi, g := range groups {
			tr := g.m.combine(base)
			if separate && gi+1 == o.LockPart {
				tr = g.m.combine(orig)
			}
			var bb box9
			for _, pt := range g.pts {
				bb.add(point9(tr, pt))
			}
			child = append(child, tr)
			boxes = append(boxes, bb)
			b.add(bb.lo)
			b.add(bb.hi)
		}
		if !separate && j == 0 {
			add("原始摆盘", root, [2]int{}, b)
		}
		doc := root
		if separate {
			x, y, row := 0., 0., 0.
			b = box9{}
			for i, bb := range boxes {
				if x+bb.dim(0) > W-10 {
					x = 0
					y += row + o.Gap
					row = 0
				}
				for k, v := range [3]float64{x, y, 0} {
					child[i][3][k] += v - bb.lo[k]
				}
				b.add([3]float64{x, y, 0})
				b.add([3]float64{x + bb.dim(0), y + bb.dim(1), bb.dim(2)})
				row = max(row, bb.dim(1))
				x += bb.dim(0) + o.Gap
			}
			doc = replace9(doc, comp9, child)
			base = transform("", 1)
		}
		if b.dim(0) > W || b.dim(1) > D || b.dim(2) > s.size[2]+.001 {
			continue
		}
		title := fmt.Sprintf("平转 %d°", a.z)
		if a.x != 0 {
			title += fmt.Sprintf(" · 绕 %s %d°", axis, deg)
		}
		if separate {
			if o.LockPart > 0 {
				title += fmt.Sprintf(" · 第 %d 件方向锁定", o.LockPart)
			}
			title = fmt.Sprintf("间距 %.0f mm · ", o.Gap) + title
		}
		opts := 1
		if multi && !o.LockTower {
			opts = 4
			if !o.Fixed && j == 0 {
				opts = 2
				if o.Limit == 3 && o.Tilt {
					opts = 1
				}
			}
			if j > 0 && !o.Fixed {
				opts = 1
			}
		}
		if o.Fixed && !multi {
			opts = 5
		}
		if o.Fixed && multi && !o.LockTower {
			opts = o.Limit
		}
		for t := 0; t < opts && len(s.list) < o.Limit; t++ {
			cx, cy := W/2, D/2
			label := title
			var tower [2]int
			if multi && !o.LockTower {
				side := (t + j) % 4
				gap := o.Gap + float64(t/4)*5
				tw := 35.
				if v := str(s.cfg["prime_tower_width"]); v != "" {
					tw = max(30, num6(v))
				}
				dx, dy := b.dim(0)/2, b.dim(1)/2
				var tx, ty float64
				switch side {
				case 0:
					cx = min(cx, W-10-tw-gap-dx)
					tx = cx + dx + gap
					ty = cy - 10
				case 1:
					cy = min(cy, D-10-36-gap-dy)
					tx = cx - tw/2
					ty = cy + dy + gap
				case 2:
					cx = max(cx, 10+tw+gap+dx)
					tx = cx - dx - gap - tw
					ty = cy - 10
				case 3:
					cy = max(cy, 10+36+gap+dy)
					tx = cx - tw/2
					ty = cy - dy - gap - 36
				}
				tower = [2]int{int(math.Round(tx)), int(math.Round(ty))}
				label += fmt.Sprintf(" · 塔预设 %d,%d", tower[0], tower[1])
			} else if t > 0 {
				cx += []float64{0, -1, 1, 0, 0}[t] * (W - b.dim(0)) * .2
				cy += []float64{0, 0, 0, -1, 1}[t] * (D - b.dim(1)) * .2
				label += fmt.Sprintf(" · 中心 %.0f,%.0f", cx, cy)
			} else if j == 0 && !separate && !o.Fixed {
				continue
			}
			if cx-b.dim(0)/2 < 0 || cx+b.dim(0)/2 > W || cy-b.dim(1)/2 < 0 || cy+b.dim(1)/2 > D {
				continue
			}
			tr := base
			tr[3][0] += cx - (b.lo[0]+b.hi[0])/2
			tr[3][1] += cy - (b.lo[1]+b.hi[1])/2
			tr[3][2] -= b.lo[2]
			add(label, replace9(doc, item9, []matrix{tr}), tower, b)
		}
	}
	assert(len(names) > 0, "放不下，请减小间距或拆盘。")
	current9 = s
	return Obj{"id": s.token, "names": names, "multi": multi, "size": s.size}
}
func (s *batch9) build(c *choice9) ([]byte, Obj) {
	var buf bytes.Buffer
	out := zip.NewWriter(&buf)
	cfg := Obj{}
	for k, v := range s.cfg {
		cfg[k] = v
	}
	if c.tower[0] != 0 {
		cfg["wipe_tower_x"] = []string{str(c.tower[0])}
		cfg["wipe_tower_y"] = []string{str(c.tower[1])}
	}
	for _, f := range s.z.File {
		var b []byte
		switch member(f.Name) {
		case member(config7):
			b = dump(cfg)
		case "3d/3dmodel.model":
			b = c.xml
		default:
			must(out.Copy(f))
			continue
		}
		w, e := out.Create(f.Name)
		must(e)
		_, e = w.Write(b)
		must(e)
	}
	must(out.Close())
	return buf.Bytes(), cfg
}
func trial9(r Req) Obj {
	s := current9
	assert(s != nil && s.token == r.ID && r.Plate >= 0 && r.Plate < len(s.list), "本轮已失效，请重新试切")
	c := s.list[r.Plate]
	data, cfg := s.build(c)
	if r.Open {
		assert(c.result != nil && c.sum == sha256.Sum256(data), "只允许保存已试切的工程")
		must(os.MkdirAll(dir, 0700))
		folder, e := os.MkdirTemp(dir, "Layout-"+time.Now().Format("0102-150405")+"-")
		must(e)
		file := join(folder, "Print.3mf")
		write(file, data)
		write(join(folder, "report.txt"), []byte("\ufeff层序 0.9.1  "+c.name+"\r\n"+s.machine+" / "+s.bed+"\r\n"+fmt.Sprintf("试切 %.1f 秒，空驶 %.1f 秒，%.2f 克。请复核接地、支撑与擦料塔。\r\n", c.result["time"], c.result["travel"], c.result["grams"])+s.report+"\r\n最终摆盘数据（优先于前述初始位置）\r\n"+string(dump(c.result))))
		history[filepath.Base(folder)] = file
		return Obj{"id": filepath.Base(folder), "path": file}
	}
	d := temp()
	defer os.RemoveAll(d)
	file := join(d, "Print.3mf")
	write(file, data)
	run(d, program(s.studio, "bambu-studio"), "--debug", "2", "--outputdir", d, "--export-settings", "actual.json", "--slice", "0", file)
	a := load(join(d, "actual.json"))
	for _, k := range []string{"printer_settings_id", "curr_bed_type", "filament_colour", "filament_settings_id", "enable_support", "print_settings_id", "layer_height", "filament_map", beds[s.bed], beds[s.bed] + "_initial_layer"} {
		if cfg[k] != nil {
			assert(str(a[k]) == str(cfg[k]), "重新加载后不一致 "+k)
		}
	}
	info := load(join(d, "result.json"))
	ps := arr(info["sliced_plates"])
	assert(len(ps) == 1 && num6(info["return_code"]) == 0, "Studio 未能完成单盘切片")
	p := ps[0].(Obj)
	ft := p["feature_type_times"].(Obj)
	grams, sup := 0., 0.
	for _, x := range arr(p["filaments"]) {
		grams += num6(x.(Obj)["total_used_g"])
	}
	for k, v := range ft {
		if strings.HasPrefix(k, "Support") {
			sup += num6(v)
		}
	}
	assert(grams > 0 && num6(p["total_predication"]) > 0, "试切无有效数据")
	g := join(d, "plate_1.gcode")
	out := preview8(g, int(s.size[0]), int(s.size[1]))
	if len(arr(cfg["filament_colour"])) > 1 {
		out["bed"] = inspectBed(g, first(cfg[beds[s.bed]+"_initial_layer"]), first(cfg[beds[s.bed]]))
	}
	out["name"] = c.name
	out["height"] = c.h
	out["ratio"] = c.slender
	out["time"] = p["total_predication"]
	out["grams"] = grams
	out["swaps"] = p["filament_change_times"]
	out["supportTime"] = sup
	out["warning"] = str(p["warning_message"])
	out["travel"] = ft["Travel"]
	out["towerTime"] = ft["Prime tower"]
	out["index"] = r.Plate
	out["towerX"] = cfg["wipe_tower_x"]
	out["towerY"] = cfg["wipe_tower_y"]
	c.sum = sha256.Sum256(data)
	c.result = Obj{}
	for k, v := range out {
		if k != "image" {
			c.result[k] = v
		}
	}
	return out
}
