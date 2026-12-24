// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"encoding/xml"

	"archive/zip"
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const config7 = "Metadata/project_settings.config"
const model7 = "Metadata/model_settings.config"

type project7 struct {
	detail        Obj
	rawScale      bool
	dir, id, mesh string
	meta          []byte
	settings      Obj
	counts        []int
	drop          []bool
	total, small  int
	groups        []int
}

var cached7 *project7

func release7() {
	if cached7 != nil {
		os.RemoveAll(cached7.dir)
		cached7 = nil
	}
}
func read7(f *zip.File, limit uint64) []byte {
	assert(f.UncompressedSize64 <= limit, "工程数据过大")
	a, e := f.Open()
	must(e)
	defer a.Close()
	b, e := io.ReadAll(a)
	must(e)
	return b
}
func code7(i int) string {
	if i == 0 {
		return "4"
	}
	if i == 1 {
		return "8"
	}
	return fmt.Sprintf("%XC", i-2)
}
func attr7(b []byte, k string) (int, int) {
	i := bytes.Index(b, []byte(k+"=\""))
	if i < 0 {
		return -1, -1
	}
	i += len(k) + 2
	j := bytes.IndexByte(b[i:], '"')
	assert(j >= 0, "属性不完整")
	return i, i + j
}
func index7(line []byte, k string) int {
	a, b := attr7(line, k)
	assert(a >= 0, "三角面索引缺失")
	n, e := strconv.Atoi(string(line[a:b]))
	must(e)
	return n
}
func walk7(f *zip.File, fn func([]byte)) {
	s, e := f.Open()
	must(e)
	defer s.Close()
	r := bufio.NewReaderSize(s, 1<<20)
	for {
		line, e := r.ReadSlice('\n')
		if len(line) > 0 {
			fn(line)
		}
		if e == io.EOF {
			return
		}
		must(e)
	}
}
func (u *project7) scan(f *zip.File) {
	var parent []int32
	root := func(x int32) int32 {
		assert(x >= 0 && int(x) < len(parent), "三角面引用异常")
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	lookup := map[string]int{}
	for i := range u.counts {
		lookup[code7(i)] = i
	}
	meshes := 0
	cross := cross7{disabled: !u.rawScale}
	walk7(f, func(line []byte) {
		b := bytes.TrimSpace(line)
		if bytes.HasPrefix(b, []byte("<mesh>")) {
			meshes++
		}
		if bytes.HasPrefix(b, []byte("<vertex ")) {
			assert(len(parent) < 10000000, "顶点数超限")
			cross.vertex(b)
			parent = append(parent, int32(len(parent)))
			return
		}
		if !bytes.HasPrefix(b, []byte("<triangle ")) {
			assert(!bytes.Contains(b, []byte("<triangle ")), "请先用 Studio 另存标准单网格工程")
			return
		}
		assert(bytes.Count(b, []byte("<triangle ")) == 1, "非标准网格布局")
		a, z := attr7(b, "paint_color")
		assert(a >= 0, "有未涂色的三角面，暂不重排其默认料号")
		c, ok := lookup[string(b[a:z])]
		assert(ok, "检测到细分画笔或未知色码，保留原件，请使用原工程色卡功能")
		u.counts[c]++
		u.total++
		assert(u.total <= 20000000, "三角面过多")
		ids := [3]int{index7(b, "v1"), index7(b, "v2"), index7(b, "v3")}
		for _, id := range ids {
			assert(id >= 0 && id < len(parent), "顶点索引超出范围")
		}
		cross.face(ids)
		r := root(int32(ids[0]))
		for _, k := range ids[1:] {
			t := root(int32(k))
			parent[t] = r
		}
	})
	assert(meshes == 1 && u.total > 0, "仅支持单网格、逐整面涂色的拓竹工程")
	u.detail = cross.report(num6(first(u.settings["nozzle_diameter"])))
	sizes := map[int32]int{}
	for i := range parent {
		parent[i] = root(int32(i))
		sizes[parent[i]]++
	}
	assert(len(sizes) <= 20000, "独立区域过多，暂不处理")
	for _, n := range sizes {
		u.groups = append(u.groups, n)
	}
	slices.Sort(u.groups)
	slices.Reverse(u.groups)
	u.drop = make([]bool, len(parent))
	for i, r := range parent {
		if sizes[r]*100 < u.groups[0] {
			u.drop[i] = true
			u.small++
		}
	}
}
func paint7(w http.ResponseWriter, q *http.Request) {
	d := temp()
	keep := false
	defer func() {
		if !keep {
			os.RemoveAll(d)
		}
	}()
	file := join(d, "original.3mf")
	o, e := os.Create(file)
	must(e)
	defer o.Close()
	_, e = io.Copy(o, http.MaxBytesReader(w, q.Body, 1<<30))
	must(e)
	must(o.Close())
	z, e := zip.OpenReader(file)
	must(e)
	defer z.Close()
	u := &project7{dir: d, id: rand.Text()}
	var mesh *zip.File
	var size uint64
	seen := map[string]bool{}
	for _, f := range z.File {
		assert(!seen[f.Name], "重复工程条目")
		seen[f.Name] = true
		assert(f.UncompressedSize64 <= 3<<30, "文件过大")
		size += f.UncompressedSize64
		assert(size <= 3<<30, "展开数据超过 3 GiB")
		assert(!strings.Contains(strings.ToLower(f.Name), ".gcode"), "请另存未切片的 3MF")
		switch f.Name {
		case "3D/3dmodel.model":
			u.rawScale = noScale7(read7(f, 8<<20))
		case config7:
			must(json.Unmarshal(read7(f, 16<<20), &u.settings))
		case model7:
			u.meta = read7(f, 16<<20)
		default:
			if strings.HasPrefix(f.Name, "3D/Objects/") && strings.HasSuffix(f.Name, ".model") {
				assert(mesh == nil, "多对象工程请使用分件配色")
				mesh = f
				u.mesh = f.Name
			}
		}
	}
	p := u.settings
	cols := arr(p["filament_colour"])
	n := len(cols)
	assert(mesh != nil && bytes.Count(u.meta, []byte("<plate>")) == 1 && n >= 2 && n <= 18, "需要单盘、单网格、2 至 18 色拓竹工程")
	assert(strings.HasPrefix(str(p["printer_settings_id"]), "Bambu Lab X2D "), "保色减色只接受 X2D 工程")
	for _, k := range []string{"filament_settings_id", "filament_type", "chamber_temperatures", beds[str(p["curr_bed_type"])], beds[str(p["curr_bed_type"])] + "_initial_layer"} {
		a := arr(p[k])
		assert(len(a) == n, "缺少完整耗材或板温信息 "+k)
		for _, x := range a {
			assert(str(x) == str(a[0]), "原工程含异材、不同耗材预设或不一致的温度，请先统一")
		}
	}
	assert(first(p["filament_type"]) == "PLA", "本版保色重排支持同款 PLA")
	for _, k := range []string{beds[str(p["curr_bed_type"])], beds[str(p["curr_bed_type"])] + "_initial_layer"} {
		v := num6(first(p[k]))
		assert(v > 0 && v <= 60, "原工程 PLA 板温需在 0 至 60°C 内且非零")
	}
	for _, k := range []string{"support_filament", "support_interface_filament"} {
		assert(str(p[k]) == "0", "原工程含固定支撑料号，请先改为默认")
	}
	for _, c := range cols {
		assert(regexp.MustCompile("^#[A-Fa-f0-9]{6}$").MatchString(str(c)), "不支持的色卡")
	}
	u.counts = make([]int, n)
	u.scan(mesh)
	release7()
	cached7 = u
	keep = true
	must(json.NewEncoder(w).Encode(Obj{"detail": u.detail, "id": u.id, "colors": cols, "counts": u.counts, "total": u.total, "vertices": len(u.drop), "groups": u.groups, "small": u.small, "machine": p["printer_settings_id"], "bed": p["curr_bed_type"], "temp": first(p[beds[str(p["curr_bed_type"])]]), "layer": p["layer_height"], "support": p["enable_support"], "walls": p["wall_loops"], "top_shell_layers": p["top_shell_layers"], "bottom_shell_layers": p["bottom_shell_layers"], "speed": p["outer_wall_speed"], "fil": first(p["filament_settings_id"])}))
}

type plan7 struct {
	Map   []int
	Right int
	Clean bool
}

func select7(v []any, n int, keys []int) []any {
	assert(len(v)%n == 0, "耗材数据列数异常")
	m := len(v) / n
	a := []any{}
	for _, i := range keys {
		a = append(a, v[i*m:(i+1)*m]...)
	}
	return a
}
func resize7(p Obj, n int, keys []int) {
	for k, x := range p {
		v := arr(x)
		if len(v) == 0 {
			continue
		}
		switch k {
		case "inherits_group", "different_settings_to_system":
			assert(len(v) == n+2, "预设继承列数不匹配")
			a := []any{v[0]}
			for _, i := range keys {
				a = append(a, v[i+1])
			}
			p[k] = append(a, v[n+1])
		case "flush_volumes_matrix":
			assert(len(v)%(n*n) == 0, "冲刷矩阵尺寸异常")
			a := []any{}
			for l := 0; l < len(v); l += n * n {
				for _, i := range keys {
					for _, j := range keys {
						a = append(a, v[l+i*n+j])
					}
				}
			}
			p[k] = a
		case "filament_dev_value_count":
			for i, s := range v {
				key, val, ok := strings.Cut(str(s), ":")
				assert(ok, "耗材分组信息异常")
				ns := strings.Split(val, ",")
				assert(len(ns) == n, "耗材扩展数据不匹配")
				var a []string
				for _, j := range keys {
					a = append(a, ns[j])
				}
				v[i] = key + ":" + strings.Join(a, ",")
			}
		case "filament_self_index":
			a := select7(v, n, keys)
			for i := range a {
				a[i] = str(i/(len(v)/n) + 1)
			}
			p[k] = a
		case "extruder_ams_count":
			p[k] = []string{}
		case "filament_nozzle_map":
			p[k] = []string{"1"}
		default:
			if (strings.HasPrefix(k, "filament_") || strings.Contains(arrays7, " "+k+" ")) && len(v) >= n && len(v)%n == 0 {
				p[k] = select7(v, n, keys)
			}
		}
	}
}
func (u *project7) transform(f *zip.File, w io.Writer, mapping []int, clean bool) (int, []int) {
	codes := map[string]int{}
	for i, j := range mapping {
		codes[code7(i)] = j
	}
	var idx []int
	nv := 0
	if clean {
		idx = make([]int, len(u.drop))
		for i, drop := range u.drop {
			idx[i] = nv
			if !drop {
				nv++
			}
		}
	}
	bw := bufio.NewWriterSize(w, 1<<20)
	count, vertex := 0, 0
	counts := make([]int, len(mapping))
	walk7(f, func(line []byte) {
		b := bytes.TrimSpace(line)
		if clean && bytes.HasPrefix(b, []byte("<vertex ")) {
			vertex++
			if u.drop[vertex-1] {
				return
			}
		}
		if bytes.HasPrefix(b, []byte("<triangle ")) {
			a, z := attr7(line, "paint_color")
			j := codes[string(line[a:z])]
			if clean {
				v := [3]int{index7(line, "v1"), index7(line, "v2"), index7(line, "v3")}
				if u.drop[v[0]] {
					return
				}
				for t, k := range []string{"v1", "v2", "v3"} {
					l, h := attr7(line, k)
					line = bytes.Join([][]byte{line[:l], []byte(str(idx[v[t]])), line[h:]}, nil)
				}
				a, z = attr7(line, "paint_color")
			}
			count++
			counts[j]++
			bw.Write(line[:a])
			bw.WriteString(code7(j))
			bw.Write(line[z:])
			return
		}
		bw.Write(line)
	})
	must(bw.Flush())
	return count, counts
}
func job7(r Req) Obj {
	u := cached7
	assert(u != nil && u.id == r.ID, "请重新读取原始手办")
	assert(r.Machine == "X2D" && r.AMS >= 1 && r.AMS <= 2, "请选 X2D 和正确的 AMS 数量")
	var plan plan7
	must(json.Unmarshal([]byte(r.Report), &plan))
	n := len(u.counts)
	assert(len(plan.Map) == n, "色卡数量已变")
	keys := []int{}
	for i, j := range plan.Map {
		assert(j >= 0 && j < n && plan.Map[j] == j, "请直接映射到保留色，不支持串联")
		if j == i {
			keys = append(keys, i)
		}
	}
	m := len(keys)
	assert(m >= 2 && m <= 4*r.AMS+1, "需要 2 色以上且不能超出供料能力")
	assert(plan.Right >= -1 && plan.Right < m && (plan.Right >= 0 || m <= 4*r.AMS), "外置卷分配无效")
	ns := make([]string, m)
	for i := range ns {
		ns[i] = "1"
		if i == plan.Right {
			ns[i] = "2"
		}
	}
	mapping := make([]int, n)
	for i, j := range plan.Map {
		mapping[i] = slices.Index(keys, j)
	}
	var p Obj
	must(json.Unmarshal(dump(u.settings), &p))
	assert(str(p["printer_settings_id"]) == "Bambu Lab X2D "+r.Nozzle+" nozzle" && str(p["curr_bed_type"]) == r.Bed, "请匹配原工程的 X2D 喷嘴与打印板")
	validate(p, r.Changes)
	if x, ok := r.Changes["layer_height"]; ok {
		machine, _ := r.machine()
		assert(num6(x) >= num6(first(machine["min_layer_height"])) && num6(x) <= num6(first(machine["max_layer_height"])), "层高超出喷嘴范围")
	}
	resize7(p, n, keys)
	p["filament_map"] = ns
	p["filament_map_mode"] = "Manual"
	if plan.Right >= 0 {
		p["wipe_tower_x"] = []string{"55"}
		p["wipe_tower_y"] = []string{"161"}
	}
	diff := arr(p["different_settings_to_system"])
	if len(diff) == 0 {
		diff = make([]any, m+2)
		for i := range diff {
			diff[i] = ""
		}
		p["different_settings_to_system"] = diff
	}
	meta := string(u.meta)
	for k, v := range r.Changes {
		p[k] = v
		if !slices.Contains(strings.Split(str(diff[0]), ";"), k) {
			diff[0] = strings.Trim(str(diff[0])+";"+k, ";")
		}
		meta = regexp.MustCompile("<metadata key=\""+k+"\" value=\"[^\"]*\"\\s*/>").ReplaceAllString(meta, "")
	}
	if len(r.Changes) > 0 {
		parents := arr(p["inherits_group"])
		if len(parents) == 0 {
			parents = make([]any, m+2)
			for i := range parents {
				parents[i] = ""
			}
			p["inherits_group"] = parents
		}
		if str(parents[0]) == "" {
			parents[0] = p["print_settings_id"]
		}
		p["print_settings_id"] = "FormPrint " + str(m) + "C " + str(p["layer_height"]) + "mm " + time.Now().Format("150405.000")
	}
	meta = regexp.MustCompile("<metadata key=\"filament_(map_mode|maps|volume_maps)\" [^>]*>").ReplaceAllString(meta, "")
	meta = strings.Replace(meta, "<plate>", "<plate>\n    <metadata key=\"filament_map_mode\" value=\"Manual\"/>\n    <metadata key=\"filament_maps\" value=\""+strings.Join(ns, " ")+"\"/>\n    <metadata key=\"filament_volume_maps\" value=\""+strings.TrimSpace(strings.Repeat("0 ", m))+"\"/>", 1)
	meta = regexp.MustCompile("(<metadata key=\"extruder\" value=\")([0-9]+)\"").ReplaceAllStringFunc(meta, func(x string) string {
		i, j := attr7([]byte(x), "value")
		t, _ := strconv.Atoi(x[i:j])
		if t == 0 {
			return x
		}
		assert(t <= n, "默认料号越界")
		return x[:i] + str(mapping[t-1]+1) + x[j:]
	})
	d := temp()
	defer os.RemoveAll(d)
	file := join(d, "Print.3mf")
	z, e := zip.OpenReader(join(u.dir, "original.3mf"))
	must(e)
	defer z.Close()
	o, e := os.Create(file)
	must(e)
	defer o.Close()
	zw := zip.NewWriter(o)
	count := 0
	var counts []int
	for _, f := range z.File {
		switch f.Name {
		case u.mesh:
			w, e := zw.Create(f.Name)
			must(e)
			count, counts = u.transform(f, w, mapping, plan.Clean)
		case config7, model7:
		default:
			must(zw.Copy(f))
		}
	}
	for _, c := range counts[:m] {
		assert(c > 0, "保留色没有对应的三角面，请合并空槽")
	}
	meta = strings.ReplaceAll(meta, "face_count=\""+str(u.total)+"\"", "face_count=\""+str(count)+"\"")
	var parsed struct{ XMLName xml.Name }
	must(xml.Unmarshal([]byte(meta), &parsed))
	assert(parsed.XMLName.Local == "config", "模型参数结构异常")
	for k, b := range map[string][]byte{model7: []byte(meta), config7: dump(p)} {
		w, e := zw.Create(k)
		must(e)
		_, e = w.Write(b)
		must(e)
	}
	must(zw.Close())
	must(o.Close())
	exe := program(r.Studio, "bambu-studio")
	args := []string{"--debug", "2", "--outputdir", d, "--export-settings", "actual.json"}
	if r.Compare {
		args = append(args, "--slice", "0")
	}
	run(d, exe, append(args, file)...)
	actual := load(join(d, "actual.json"))
	for _, k := range []string{"printer_settings_id", "filament_map", "filament_colour", "filament_settings_id", "curr_bed_type", "layer_height", "enable_support", beds[r.Bed], beds[r.Bed] + "_initial_layer"} {
		assert(str(actual[k]) == str(p[k]), "重载不一致 "+k)
	}
	for k, v := range r.Changes {
		assert(str(actual[k]) == str(v), "未保留 "+k)
	}
	if r.Layout {
		return begin9(read(file), r)
	}
	result := Obj{"faces": count, "counts": counts[:m], "colors": p["filament_colour"], "nozzles": ns, "changes": r.Changes, "map": plan.Map, "clean": plan.Clean, "bed": r.Bed, "height": p["layer_height"], "support": p["enable_support"]}
	if r.Compare {
		a := load(join(d, "result.json"))
		plates := arr(a["sliced_plates"])
		assert(len(plates) == 1 && num6(a["return_code"]) == 0, "试切失败")
		b := plates[0].(Obj)
		g := 0.
		for _, x := range arr(b["filaments"]) {
			g += num6(x.(Obj)["total_used_g"])
		}
		assert(g > 0, "无有效用料")
		result["grams"] = g
		result["seconds"] = b["total_predication"]
		result["swaps"] = b["filament_change_times"]
		result["warning"] = b["warning_message"]
		result["bedVerified"] = inspectBed(join(d, "plate_1.gcode"), first(p[beds[r.Bed]+"_initial_layer"]), first(p[beds[r.Bed]]))
	}
	must(os.MkdirAll(dir, 0700))
	folder, e := os.MkdirTemp(dir, time.Now().Format("20060102-150405")+"-")
	must(e)
	path := join(folder, "Print.3mf")
	write(path, read(file))
	result["id"] = filepath.Base(folder)
	history[filepath.Base(folder)] = path
	result["path"] = path
	data, _ := json.MarshalIndent(result, "", "  ")
	write(join(folder, "report.txt"), []byte("\ufeff层序 0.9.1 逐面保色工程。map 是从 0 开始的原色目标序号，nozzles 中 2 为外置卷。仅供预览，请在 Studio 复核冲刷量及支撑。原缩略图可能显示旧色。\r\n"+string(data)))
	return result
}
