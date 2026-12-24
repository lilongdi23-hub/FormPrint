// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"net/url"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
)

type pt struct {
	X float64 `xml:"x,attr"`
	Y float64 `xml:"y,attr"`
	Z float64 `xml:"z,attr"`
}
type tri struct {
	A int `xml:"v1,attr"`
	B int `xml:"v2,attr"`
	C int `xml:"v3,attr"`
}
type ref3 struct {
	ID        int    `xml:"objectid,attr"`
	Path      string `xml:"path,attr"`
	T         string `xml:"transform,attr"`
	Printable string `xml:"printable,attr"`
}
type obj3 struct {
	ID    int    `xml:"id,attr"`
	Name  string `xml:"name,attr"`
	Kind  string `xml:"type,attr"`
	V     []pt   `xml:"mesh>vertices>vertex"`
	F     []tri  `xml:"mesh>triangles>triangle"`
	Kids  []ref3 `xml:"components>component"`
	PID   int    `xml:"pid,attr"`
	Index int    `xml:"pindex,attr"`
}
type doc3 struct {
	Unit      string `xml:"unit,attr"`
	Objects   []obj3 `xml:"resources>object"`
	Items     []ref3 `xml:"build>item"`
	Materials []struct {
		ID   int `xml:"id,attr"`
		Base []struct {
			Color string `xml:"displaycolor,attr"`
		} `xml:"base"`
	} `xml:"resources>basematerials"`
	Colors []struct {
		ID   int `xml:"id,attr"`
		List []struct {
			Color string `xml:"color,attr"`
		} `xml:"color"`
	} `xml:"resources>colorgroup"`
}
type metadata []struct {
	K string `xml:"key,attr"`
	V string `xml:"value,attr"`
}

func (m metadata) get(k string) string {
	for _, x := range m {
		if x.K == k {
			return x.V
		}
	}
	return ""
}

type part3 struct {
	ID   int      `xml:"id,attr"`
	Kind string   `xml:"subtype,attr"`
	M    metadata `xml:"metadata"`
}
type objectCfg struct {
	ID    int      `xml:"id,attr"`
	M     metadata `xml:"metadata"`
	Parts []part3  `xml:"part"`
}
type modelCfg struct {
	Objects []objectCfg `xml:"object"`
	Plates  []struct {
		M         metadata `xml:"metadata"`
		Instances []struct {
			M metadata `xml:"metadata"`
		} `xml:"model_instance"`
	} `xml:"plate"`
}

// 3MF uses row vectors. The local transform is applied before its parent's.
type matrix [4][3]float64

func transform(v string, scale float64) matrix {
	a := matrix{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}, {0, 0, 0}}
	if v == "" {
		return a
	}
	fields := strings.Fields(v)
	assert(len(fields) == 12, "3MF 变换矩阵格式有误")
	for i, s := range fields {
		x, e := strconv.ParseFloat(s, 64)
		must(e)
		if i >= 9 {
			x *= scale
		}
		a[i/3][i%3] = x
	}
	return a
}
func (m matrix) combine(parent matrix) (t matrix) {
	for i := 0; i < 4; i++ {
		for j := 0; j < 3; j++ {
			for k := 0; k < 3; k++ {
				t[i][j] += m[i][k] * parent[k][j]
			}
			if i == 3 {
				t[i][j] += parent[3][j]
			}
		}
	}
	return
}
func (m matrix) mirror() bool {
	return m[0][0]*(m[1][1]*m[2][2]-m[1][2]*m[2][1])-m[0][1]*(m[1][0]*m[2][2]-m[1][2]*m[2][0])+m[0][2]*(m[1][0]*m[2][1]-m[1][1]*m[2][0]) < 0
}
func units(u string) float64 {
	n, ok := map[string]float64{"": 1, "millimeter": 1, "micron": .001, "centimeter": 10, "inch": 25.4, "foot": 304.8, "meter": 1000}[strings.ToLower(u)]
	assert(ok, "3MF 单位无法识别")
	return n
}
func member(s string) string {
	t, e := url.PathUnescape(s)
	if e != nil {
		t = s
	}
	return strings.ToLower(strings.TrimPrefix(path.Clean("/"+strings.ReplaceAll(t, "\\", "/")), "/"))
}
func index(a any, i int) string {
	b := arr(a)
	if i < 0 || i >= len(b) {
		return ""
	}
	return str(b[i])
}
func num(s string) int { v, _ := strconv.Atoi(s); return v }
func load3MF(b []byte, selected int) Obj {
	z, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	assert(e == nil, "3MF 压缩包无法读取，请确认文件完整。")
	return extract(z, selected, nil)
}
func extract(z *zip.Reader, selected int, cache *spool) Obj {
	fs := map[string]*zip.File{}
	for _, f := range z.File {
		fs[member(f.Name)] = f
	}
	remain := int64(3 << 30)
	readFile := func(n string) []byte {
		f := fs[n]
		assert(f != nil, "3MF 缺少内部模型 "+n)
		assert(f.UncompressedSize64 <= 64<<20 && f.UncompressedSize64 <= uint64(remain), "3MF 展开后过大，请拆盘或简化")
		a, e := f.Open()
		must(e)
		defer a.Close()
		data, e := io.ReadAll(io.LimitReader(a, remain+1))
		must(e)
		remain -= int64(len(data))
		assert(remain >= 0, "3MF 展开后过大")
		return data
	}
	root := "3d/3dmodel.model"
	if fs["_rels/.rels"] != nil {
		var rel struct {
			Items []struct {
				Type   string `xml:"Type,attr"`
				Target string `xml:"Target,attr"`
			} `xml:"Relationship"`
		}
		must(xml.Unmarshal(readFile("_rels/.rels"), &rel))
		for _, a := range rel.Items {
			if strings.HasSuffix(a.Type, "/3dmodel") {
				root = member(a.Target)
				break
			}
		}
	}
	if fs[root] == nil {
		for n := range fs {
			if strings.HasSuffix(n, ".model") && !strings.Contains(n, "/objects/") {
				root = n
				break
			}
		}
	}
	assert(fs[root] != nil, "没有可编辑的模型网格。请从 Studio 导出工程 3MF，纯切片文件不能还原为实体。")
	var cfg modelCfg
	var proj Obj
	if fs["metadata/model_settings.config"] != nil {
		must(xml.Unmarshal(readFile("metadata/model_settings.config"), &cfg))
	}
	if fs["metadata/project_settings.config"] != nil {
		must(json.Unmarshal(bytes.TrimPrefix(readFile("metadata/project_settings.config"), []byte{239, 187, 191}), &proj))
	}
	ids := map[string]bool{}
	plates := []string{}
	for i, p := range cfg.Plates {
		plates = append(plates, fmt.Sprintf("第 %d 盘  %s（%d 个实例）", i+1, p.M.get("plater_name"), len(p.Instances)))
		if selected == i+1 {
			for _, instance := range p.Instances {
				j := instance.M.get("instance_id")
				if j == "" {
					j = "0"
				}
				ids[instance.M.get("object_id")+"/"+j] = true
			}
		}
	}
	if len(plates) > 1 && selected == 0 {
		return Obj{"plates": plates}
	}
	if len(plates) > 1 {
		assert(selected > 0 && selected <= len(plates) && len(ids) > 0, "所选盘没有可导入的实体，请另选一盘。")
	}
	settings := map[int]objectCfg{}
	for _, a := range cfg.Objects {
		settings[a.ID] = a
	}
	docs := map[string]*doc3{}
	paint := false
	skipped := false
	get := func(n string) *doc3 {
		if v := docs[n]; v != nil {
			return v
		}
		v := parseDoc(fs[n], &remain, &paint)
		docs[n] = v
		return v
	}
	d := get(root)
	assert(len(d.Items) > 0, "工程内没有可打印的构建项。请确认是含模型的 3MF。")
	result := []Obj{}
	total, visits := 0, 0
	var visit func(string, ref3, matrix, int, int, int)
	visit = func(src string, r ref3, parent matrix, top, ex, depth int) {
		visits++
		assert(depth < 36 && visits <= 30000, "3MF 组件层级过深或重复次数过多")
		if r.Printable == "0" || r.Printable == "false" {
			skipped = true
			return
		}
		m := transform(r.T, units(get(src).Unit)).combine(parent)
		if r.Path != "" {
			next := member(r.Path)
			if !strings.HasPrefix(r.Path, "/") && fs[member(path.Join(path.Dir(src), r.Path))] != nil {
				next = member(path.Join(path.Dir(src), r.Path))
			}
			src = next
		}
		doc := get(src)
		unit := units(doc.Unit)
		var o *obj3
		for i := range doc.Objects {
			if doc.Objects[i].ID == r.ID {
				o = &doc.Objects[i]
				break
			}
		}
		assert(o != nil, "3MF 的组件引用无效")
		if o.Kind != "" && o.Kind != "model" && o.Kind != "solidsupport" {
			skipped = true
			return
		}
		sc := settings[top]
		name := o.Name
		if depth == 0 {
			ex = num(sc.M.get("extruder"))
			if name == "" {
				name = sc.M.get("name")
			}
		}
		for _, p := range sc.Parts {
			if p.ID == o.ID {
				if p.Kind != "" && p.Kind != "normal_part" {
					if strings.Contains(strings.ToLower(p.Kind), "negative") {
						panic("检测到负体积，单独导入会丢失孔洞。请先在 Studio 中将布尔运算后的模型导出为 STL。")
					}
					skipped = true
					return
				}
				if s := p.M.get("name"); s != "" {
					name = s
				}
				if v := num(p.M.get("extruder")); v > 0 {
					ex = v
				}
			}
		}
		for _, kid := range o.Kids {
			visit(src, kid, m, top, ex, depth+1)
		}
		if len(o.F) == 0 {
			return
		}
		total += len(o.F)
		assert(total <= 20000000 && len(result) < 10000, "单盘超过 2000 万面或 1 万个网格，建议按盘拆分。")
		var row Obj
		if cache != nil {
			row = cache.mesh(o, m, unit)
		} else {
			points := make([]byte, 36*len(o.F))
			at := 0
			mirror := m.mirror()
			for _, t := range o.F {
				if mirror {
					t.B, t.C = t.C, t.B
				}
				for _, idx := range [3]int{t.A, t.B, t.C} {
					assert(idx >= 0 && idx < len(o.V), "三角面索引无效")
					v := o.V[idx]
					for j := 0; j < 3; j++ {
						x := unit*(v.X*m[0][j]+v.Y*m[1][j]+v.Z*m[2][j]) + m[3][j]
						assert(math.Abs(x) < 1e8, "3MF 中的坐标异常")
						binary.LittleEndian.PutUint32(points[at:], math.Float32bits(float32(x)))
						at += 4
					}
				}
			}
			row = Obj{"points": points}
		}
		if ex < 1 {
			ex = 1
		}
		color := index(proj["filament_colour"], ex-1)
		if color == "" && o.PID > 0 && o.Index >= 0 {
			for _, a := range doc.Materials {
				if a.ID == o.PID && o.Index < len(a.Base) {
					color = a.Base[o.Index].Color
				}
			}
			for _, a := range doc.Colors {
				if a.ID == o.PID && o.Index < len(a.List) {
					color = a.List[o.Index].Color
				}
			}
		}
		if len(color) > 7 {
			color = color[:7]
		}
		if name == "" {
			name = fmt.Sprintf("部件 %d", len(result)+1)
		}
		row["name"] = name
		row["color"] = color
		row["fil"] = index(proj["filament_settings_id"], ex-1)
		row["slot"] = ex
		result = append(result, row)
	}
	occurrences := map[int]int{}
	for _, item := range d.Items {
		j := occurrences[item.ID]
		occurrences[item.ID]++
		if len(plates) > 1 && !ids[fmt.Sprintf("%d/%d", item.ID, j)] {
			continue
		}
		visit(root, item, transform("", 1), item.ID, 1, 0)
	}
	assert(len(result) > 0, "未找到可用几何。请选择含可打印模型的 3MF 或其他盘。")
	return Obj{"meshes": result, "paint": paint, "skipped": skipped}
}
func drawing(r Req) []byte {
	assert(r.FileType == "svg" || r.FileType == "dxf", "仅支持 SVG、DXF 轮廓")
	assert(r.Height > 0 && r.Height <= 260 && len(r.Image) < 20<<20, "请指定有效拉伸厚度，图纸应小于 20 MB")
	if r.FileType == "svg" {
		assert(!regexp.MustCompile(`(?i)<!entity|<!doctype[^>]*\[|<image\b|<script\b`).Match(r.Image), "请将 SVG 转为纯矢量路径后导入。")
	}
	d := temp()
	defer os.RemoveAll(d)
	n := "outline." + r.FileType
	write(join(d, n), r.Image)
	write(join(d, "draw.scad"), []byte(fmt.Sprintf(`linear_extrude(height=%f) import("%s");`, r.Height, n)))
	run(d, program(r.Scad, "openscad"), "-o", join(d, "draw.stl"), join(d, "draw.scad"))
	assert(exists(join(d, "draw.stl")), "拉伸未生成实体，请检查轮廓是否闭合")
	return read(join(d, "draw.stl"))
}
