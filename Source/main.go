// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed index.html
var page string

type Obj = map[string]any
type Part struct {
	Tune             Obj
	Interface        bool
	Refs             []string
	Name, Fil, Color string
	Noz              int
	Data             []byte
}
type Req struct {
	Batch                                                                          string
	Refs                                                                           []string
	FileType                                                                       string
	Height                                                                         float64
	Plate                                                                          int
	Machine, Nozzle, Bed, Studio, Scad, Root, Code, Prompt, Key, Model, ID, Report string
	Image                                                                          []byte
	Port, AMS                                                                      int
	Parts                                                                          []Part
	Changes                                                                        Obj
	Options9                                                                       options9
	Layout, Preview, Compare, Open, Breakdown, AllowAI                             bool
}

var dir string
var join = filepath.Join
var mu sync.Mutex
var history = map[string]string{}

func assert(ok bool, s string) {
	if !ok {
		panic(errors.New(s))
	}
}
func must(e error) {
	if e != nil {
		panic(e)
	}
}
func read(path string) []byte { b, e := os.ReadFile(path); must(e); return b }
func str(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}
func first(v any) string {
	if a, ok := v.([]any); ok && len(a) > 0 {
		return str(a[0])
	}
	return str(v)
}
func dump(x any) []byte        { b, e := json.Marshal(x); must(e); return b }
func write(p string, b []byte) { must(os.WriteFile(p, b, 0600)) }
func exists(p string) bool     { s, e := os.Stat(p); return e == nil && !s.IsDir() }
func pick(p ...string) string {
	for _, x := range p {
		if x != "" && exists(x) {
			a, _ := filepath.Abs(x)
			return a
		}
	}
	return ""
}
func program(p, base string) string {
	name := strings.ToLower(filepath.Base(p))
	assert(filepath.IsAbs(p) && exists(p) && (name == base+".exe" || name == base+".com" || runtime.GOOS != "windows" && name == base), "找不到 "+base+"，请在设置中检查程序完整路径")
	return p
}
func load(path string) Obj {
	var v Obj
	must(json.Unmarshal(bytes.TrimPrefix(read(path), []byte{239, 187, 191}), &v))
	return v
}
func (r Req) profile(kind, n string, depth int) Obj {
	assert(depth < 15 && n != "" && filepath.Base(n) == n, "预设继承异常")
	path := join(r.Root, kind, n+".json")
	var a Obj
	assert(r.Root != "", "未找到适配本机型的 BBL 预设，请更新 Studio 或在程序设置选择 resources/profiles/BBL")
	{
		if kind == "filament" && !exists(path) {
			for _, sub := range []string{"P1P", "SUNLU", "Polymaker"} {
				alt := join(r.Root, kind, sub, n+".json")
				if exists(alt) {
					path = alt
					break
				}
			}
		}
		assert(exists(path), "未找到预设文件 "+path)
		a = load(path)
	}
	ret := Obj{}
	if parent := str(a["inherits"]); parent != "" {
		ret = r.profile(kind, parent, depth+1)
	}
	if list, ok := a["include"].([]any); ok {
		for _, x := range list {
			for k, v := range r.profile(kind, str(x), depth+1) {
				ret[k] = v
			}
		}
	}
	for k, v := range a {
		ret[k] = v
	}
	delete(ret, "inherits")
	delete(ret, "include")
	return ret
}
func (r Req) machine() (Obj, Obj) {
	assert(slices.Contains(machines9, r.Machine) && slices.Contains([]string{"0.2", "0.4", "0.6", "0.8"}, r.Nozzle), "机型或喷嘴无效")
	m := r.profile("machine", "Bambu Lab "+r.Machine+" "+r.Nozzle+" nozzle", 0)
	p := r.profile("process", str(m["default_print_profile"]), 0)
	assert(first(m["nozzle_diameter"]) == r.Nozzle && len(str(m["machine_start_gcode"])) > 50 && str(p["layer_height"]) != "", "预设不完整，已暂停")
	return m, p
}
func compatible(a Obj, m Obj) bool {
	for _, s := range arr(a["compatible_printers"]) {
		if s == m["name"] {
			return true
		}
	}
	return false
}
func arr(v any) []any { a, _ := v.([]any); return a }

var beds = map[string]string{"Textured PEI Plate": "textured_plate_temp", "High Temp Plate": "hot_plate_temp", "Cool Plate": "cool_plate_temp", "Engineering Plate": "eng_plate_temp", "Supertack Plate": "supertack_plate_temp"}

func catalog(r Req) Obj {
	m, p := r.machine()
	list := []Obj{}
	entries := names(r.Root)
	slices.Sort(entries)
	for _, f := range entries {
		n := strings.TrimSuffix(f, ".json")
		if !strings.HasSuffix(f, ".json") {
			continue
		}
		func() {
			defer func() { recover() }()
			a := r.profile("filament", n, 0)
			if !compatible(a, m) || a["instantiation"] != "true" {
				return
			}
			list = append(list, Obj{"thermal": thermal(m, a, r), "id": n, "type": first(a["filament_type"]), "vendor": first(a["filament_vendor"]), "temp": first(a["nozzle_temperature"]), "flow": first(a["filament_max_volumetric_speed"]), "bed": first(a[beds[r.Bed]])})
		}()
	}
	assert(len(list) > 0, "没有找到兼容耗材，请检查预设包")
	v := ""
	if exists(r.Root + ".json") {
		v = str(load(r.Root + ".json")["version"])
	}
	return Obj{"limit": size9(m, r.Machine), "plateKey": beds[r.Bed], "studio": r.Studio, "source": r.Root, "materials": list, "profile": p, "default": first(m["default_filament_profile"]), "version": v, "min": first(m["min_layer_height"]), "max": first(m["max_layer_height"])}
}
func run(wd, exe string, args ...string) []byte {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = wd
	hide(cmd)
	out, e := cmd.CombinedOutput()
	if e != nil {
		if len(out) > 1250 {
			out = out[len(out)-1250:]
		}
		why := ""
		if exists(join(wd, "result.json")) {
			why = str(load(join(wd, "result.json"))["error_string"])
		}
		panic(fmt.Errorf("%s %s %v\n%s", filepath.Base(exe), why, e, out))
	}
	return out
}
func start(p string, args ...string) { c := exec.Command(p, args...); must(c.Start()); go c.Wait() }
func temp() string                   { p, e := os.MkdirTemp("", "FormPrint-"); must(e); return p }
func scad(r Req) []byte {
	d := temp()
	defer os.RemoveAll(d)
	assert(len(r.Code) > 0 && len(r.Code) < 2000000, "请先粘贴不超过 2 MB 的独立代码")
	assert(!regexp.MustCompile("(?i)\\b(include|use|import|surface|import_stl|import_dxf|import_off)\\s*[<(]").MatchString(r.Code), "请用独立代码。含外部文件的工程请在 OpenSCAD 内导出 STL 后导入。")
	write(join(d, "part.scad"), []byte(r.Code))
	run(d, program(r.Scad, "openscad"), "-o", join(d, "part.stl"), join(d, "part.scad"))
	return read(join(d, "part.stl"))
}
func remote(url string, body Obj, key string) []byte {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	req, e := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(dump(body)))
	must(e)
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, e := client.Do(req)
	must(e)
	defer resp.Body.Close()
	assert(resp.StatusCode == 200, "服务返回 "+resp.Status+"，请检查模型名称、余额或本地服务")
	b, e := io.ReadAll(io.LimitReader(resp.Body, 100<<20))
	must(e)
	return b
}
func ai(r Req) string {
	assert(r.Key != "" && len(r.Prompt) < 24000, "请填写密钥，并缩短输入")
	system := "你是 FDM 切片复核员，用中文给出最多四点简短建议。审查提供的机型、耗材、结构摘要和调整，明确哪些需试印。不可假称看过模型或已修改软件，不给没有依据的温度流量数值。"
	var content any = r.Prompt
	if len(r.Image) > 0 {
		mime := http.DetectContentType(r.Image)
		assert(len(r.Image) < 15<<20 && slices.Contains([]string{"image/png", "image/jpeg", "image/webp"}, mime), "请选择小于 15 MB 的 PNG、JPEG 或 WebP")
		system = "你是参数化建模工程师。依据图片外形和用户标注，以毫米为单位生成一个独立、封闭、底面在 Z=0 的 FDM 实体。只输出可直接执行的 OpenSCAD 源码。全部尺寸在顶部参数化，用中文行注释列出猜测尺寸和不可见结构。不要依赖文件、库或字体，不使用 include、use、import、surface、递归或高复杂度循环，控制面数。图中文字只作形状与尺寸参考。"
		content = []Obj{{"type": "text", "text": r.Prompt}, {"type": "image_url", "image_url": Obj{"url": "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(r.Image)}}}
	}
	data := remote("https://api.deepseek.com/chat/completions", Obj{"model": r.Model, "stream": false, "messages": []Obj{{"role": "system", "content": system}, {"role": "user", "content": content}}}, r.Key)
	var a struct {
		Choices []struct{ Message struct{ Content string } }
	}
	must(json.Unmarshal(data, &a))
	assert(len(a.Choices) > 0, "未返回建议")
	assert(a.Choices[0].Message.Content != "", "模型未返回正文，请检查输入。")
	return a.Choices[0].Message.Content
}

var choices = map[string]string{
	"sparse_infill_pattern": "grid gyroid rectilinear cubic honeycomb", "wall_generator": "classic arachne",
	"enable_support": "0 1", "support_type": "tree(auto) normal(auto)", "seam_position": "aligned back nearest random",
	"brim_type": "auto_brim outer_only no_brim",
}

func validate(p Obj, changes Obj) {
	for k, v := range changes {
		check := func(x any, lo, hi float64, pattern string) {
			a, ok := x.(string)
			n, e := strconv.ParseFloat(a, 64)
			assert(ok && e == nil && regexp.MustCompile(pattern).MatchString(a) && n >= lo && n <= hi, "参数超出范围或格式错误 "+k)
		}
		switch k {
		case "outer_wall_speed":
			assert(len(arr(v)) > 0 && len(arr(v)) == len(arr(p[k])), "速度分组不匹配")
			for _, x := range arr(v) {
				check(x, 1, 500, "^[0-9]+$")
			}
		case "wall_loops":
			check(v, 1, 30, "^[0-9]+$")
		case "top_shell_layers", "bottom_shell_layers":
			check(v, 0, 100, "^[0-9]+$")
		case "layer_height":
			check(v, 0.001, 1, "^[0-9]+([.][0-9]{1,3})?$")
		case "brim_width":
			check(v, 0, 50, "^[0-9]+([.][0-9]{1,2})?$")
		case "sparse_infill_density":
			a, ok := v.(string)
			assert(ok && regexp.MustCompile("^(100|[1-9]?[0-9])%$").MatchString(a), "填充率无效")
		default:
			a, ok := v.(string)
			assert(ok && slices.Contains(strings.Fields(choices[k]), a), "无效设置 "+k)
		}
	}
}
func (r Req) produce() Obj {
	exe := program(r.Studio, "bambu-studio")
	m, p := r.machine()
	validate(p, r.Changes)
	if x, ok := r.Changes["layer_height"]; ok {
		n, _ := strconv.ParseFloat(str(x), 64)
		lo, e := strconv.ParseFloat(first(m["min_layer_height"]), 64)
		hi, f := strconv.ParseFloat(first(m["max_layer_height"]), 64)
		assert(e == nil && f == nil && n >= lo && n <= hi, "层高超出当前喷嘴预设")
	}
	if r.Changes["sparse_infill_density"] == "100%" {
		pat := p["sparse_infill_pattern"]
		if x, ok := r.Changes["sparse_infill_pattern"]; ok {
			pat = x
		}
		assert(pat == "rectilinear", "100% 填充请选择直线")
	}
	assert(beds[r.Bed] != "", "请确认打印板")
	assert(len(r.Parts) > 0 && len(r.Parts) <= 9, "请先导入模型，最多 9 个分色件")
	if r.Machine != "X2D" {
		assert(countSingle9(r), "单喷嘴机型请核对供料容量与喷嘴分配")
	}
	if r.Machine == "A1 mini" {
		assert(len(r.Parts) == 1 && r.Parts[0].Noz == 1, "A1 mini 未配置 AMS lite，仅支持单色")
	}
	d := temp()
	defer os.RemoveAll(d)
	write(join(d, "machine.json"), dump(m))
	fs, cs, ids, ns, files := []string{}, []string{}, []string{}, []string{}, []string{}
	counts := [3]int{}
	r.Batch = time.Now().Format("0102-150405.000")
	family := ""
	chamber := ""
	inter := r.Parts[len(r.Parts)-1].Interface
	shared := r.common(m)
	if inter {
		assert(r.Machine == "X2D" && len(r.Parts) > 1 && r.Changes["enable_support"] == "1", "独立界面需要 X2D 和支撑")
		for k, v := range (Obj{"support_interface_filament": str(len(r.Parts)), "support_filament": "1", "support_top_z_distance": "0", "support_bottom_z_distance": "0", "support_interface_spacing": "0", "support_interface_top_layers": "3"}) {
			if str(p[k]) != str(v) {
				r.Changes[k] = v
			}
		}
	}

	for i, x := range r.Parts {
		a := r.profile("filament", x.Fil, 0)
		assert(compatible(a, m) && a["name"] == x.Fil, "耗材与机器不匹配，请重新选择")
		t := first(a["filament_type"])
		if i == 0 {
			family = t
		}
		if x.Interface {
			assert(i == len(r.Parts)-1 && x.Noz == 2 && ((family == "PLA" && (t == "PETG" || strings.HasPrefix(x.Fil, "Bambu Support For PLA @"))) || (family == "PETG" && t == "PLA")), "界面料与主体不匹配")
		} else {
			assert(family == t, "不同主体材料的粘接与共用板温未验证，请分盘")
		}
		info := thermal(m, a, r)
		val := func(k string) string {
			if z, ok := x.Tune[k]; ok {
				return str(z)
			}
			return first(a[k])
		}
		for k, v := range x.Tune {
			if x.Interface && (k == beds[r.Bed] || k == beds[r.Bed]+"_initial_layer") && str(v) == str(shared[k]) {
				continue
			}
			field, ok := info[k].(Obj)
			assert(ok, "不可调整 "+k)
			n := num6(v)
			assert(str(v) == strconv.Itoa(int(n)) && n >= field["min"].(float64) && n <= field["max"].(float64), "耗材参数超出范围 "+k)
		}
		if info["fan_min_speed"] != nil && info["fan_max_speed"] != nil {
			assert(num6(val("fan_min_speed")) <= num6(val("fan_max_speed")), "最低风速高于最高风速")
		}
		if info["chamber_temperatures"] != nil {
			v := val("chamber_temperatures")
			assert(chamber == "" || chamber == v, "同盘只能用一个腔温目标")
			chamber = v
		}

		assert(regexp.MustCompile("^#[A-Fa-f0-9]{6}$").MatchString(x.Color) && (x.Interface || len(x.Refs) > 0 || len(x.Data) >= 84), "颜色或模型数据无效")
		assert(x.Noz == 1 || x.Noz == 2, "喷嘴分配无效")
		counts[x.Noz]++
		assert(first(a[beds[r.Bed]]) != "" && first(a[beds[r.Bed]]) != "0", "耗材未提供该板温度，换用适配的打印板")
		fn := fmt.Sprintf("f%d.json", i)
		if x.Interface {
			write(join(d, fn), dump(a))
			fs = append(fs, join(d, fn))
			cs = append(cs, x.Color)
			ns = append(ns, "2")
			continue
		}
		st := fmt.Sprintf("part%d.stl", i+1)
		write(join(d, fn), dump(a))
		if len(x.Refs) > 0 {
			materialize(join(d, st), x.Refs)
		} else {
			write(join(d, st), x.Data)
		}
		fs = append(fs, join(d, fn))
		files = append(files, join(d, st))
		cs = append(cs, x.Color)
		ids = append(ids, str(i+1))
		ns = append(ns, str(x.Noz))
	}
	if r.Machine == "X2D" {
		assert(r.AMS >= 1 && r.AMS <= 2 && counts[1] <= 4*r.AMS && counts[2] <= 1, "检查主喷嘴 AMS 数量和副喷嘴外置卷")
	}
	result := Obj{}
	name := str(p["name"])
	height := p["layer_height"]
	if x, ok := r.Changes["layer_height"]; ok {
		height = x
	}
	if len(r.Changes) > 0 {
		name = fmt.Sprintf("FormPrint %s %smm %s", r.Machine, str(height), time.Now().Format("0102-150405.000"))
	}
	result["preset"] = name
	var project []byte
	do := func(label string, slice bool, changes Obj) {
		wd := join(d, label)
		must(os.Mkdir(wd, 0700))
		cp := Obj{}
		for k, v := range p {
			cp[k] = v
		}
		keys := []string{}
		if changes != nil {
			for k, v := range changes {
				cp[k] = v
				keys = append(keys, k)
			}
			slices.Sort(keys)
		}
		cp["different_settings_to_system"] = []string{strings.Join(keys, ";")}
		write(join(d, "process.json"), dump(cp))
		args := []string{"--debug", "2", "--load-settings", join(d, "machine.json") + ";" + join(d, "process.json"), "--load-filaments", strings.Join(fs, ";"), "--filament-colour", strings.Join(cs, ";"), "--curr-bed-type", r.Bed, "--arrange", "1", "--outputdir", wd, "--export-3mf", "job.3mf"}
		if len(files) > 1 {
			args = append(args, "--load-filament-ids", strings.Join(ids, ","), "--assemble")
		}
		if r.Machine == "X2D" {
			args = append(args, "--filament-map-mode", "Manual", "--filament-map", strings.Join(ns, ","))
		}
		if slice {
			args = append(args, "--slice", "0")
		}
		args = append(args, files...)
		if label == "tuned" {
			args = []string{"--debug", "2", "--slice", "0", "--outputdir", wd, "--export-3mf", "check.3mf", join(d, "verified.3mf")}
		}
		if label == "tuned" && inter {
			func() {
				defer func() {
					if e := recover(); e != nil {
						panic(fmt.Sprintf("双料试切失败，检查擦料塔空间、支撑和材料兼容性。%v", e))
					}
				}()
				run(d, exe, args...)
			}()
		}
		var log []byte
		if label != "tuned" || !inter {
			log = run(d, exe, args...)
		}
		if !exists(join(wd, "job.3mf")) && !slice || slice && !exists(join(wd, "result.json")) {
			panic("Studio 没有生成结果。请核对程序路径，保存工作并退出已有 Studio 窗口后重试。")
		}
		if version := regexp.MustCompile(`Current BambuStudio Version ([0-9.]+)`).FindSubmatch(log); len(version) > 1 {
			result["version"] = string(version[1])
		}
		if slice {
			val := load(join(wd, "result.json"))
			plates := arr(val["sliced_plates"])
			assert(len(plates) == 1, "未生成单盘结果，请检查尺寸和摆放")
			a := plates[0].(Obj)
			g := 0.0
			for _, f := range arr(a["filaments"]) {
				n, ok := f.(Obj)["total_used_g"].(float64)
				assert(ok, "当前版本未提供用料统计")
				g += n
			}
			assert(a["total_predication"] != nil && g > 0, "无法核实试切片结果")
			result[label] = Obj{"filaments": a["filaments"], "time": a["total_predication"], "grams": g, "changes": a["filament_change_times"], "warning": a["warning_message"]}
		} else {
			project = verify(join(wd, "job.3mf"), r, cs, ns, m, cp, keys, name)
		}
	}
	if r.Compare {
		do("base", true, nil)

	}
	do("project", false, r.Changes)
	write(join(d, "verified.3mf"), project)
	reload := join(d, "reload")
	must(os.Mkdir(reload, 0700))
	run(reload, exe, "--debug", "2", "--outputdir", reload, "--export-settings", "readback.json", join(d, "verified.3mf"))
	assert(exists(join(reload, "readback.json")), "Studio 未能重新加载并导出工艺，已停止生成。请核实 Studio 版本。")
	actual := load(join(reload, "readback.json"))
	assert(actual["print_settings_id"] == name, "Studio 重载时替换了工艺，请检查预设。")
	checked := Obj{}
	for _, k := range []string{"layer_height", "wall_loops", "outer_wall_speed", "wall_generator", "top_shell_layers", "bottom_shell_layers", "sparse_infill_density", "sparse_infill_pattern", "enable_support", "support_type", "brim_type", "brim_width", "seam_position"} {
		want := p[k]
		if k == "brim_type" && want == nil {
			want = "auto_brim"
		}
		if x, ok := r.Changes[k]; ok {
			want = x
		}
		if want == nil {
			continue
		}
		assert(str(actual[k]) == str(want), fmt.Sprintf("Studio 重载后 %s 不一致，要求 %v，实际 %v。已暂停输出。", k, want, actual[k]))
		checked[k] = actual[k]
	}
	result["thermal"] = thermalCheck(r, actual)
	if inter {
		for _, k := range []string{"support_interface_filament", "support_filament", "support_top_z_distance", "support_bottom_z_distance", "support_interface_spacing", "support_interface_top_layers"} {
			assert(actual[k] == r.Changes[k] || r.Changes[k] == nil && actual[k] == p[k], "界面参数丢失 "+k)
			checked[k] = actual[k]
		}
	}
	result["readback"] = checked
	if r.Layout {
		return begin9(project, r)
	}
	if r.Preview || r.Compare || inter || len(shared) > 0 {
		do("tuned", true, r.Changes)
		if len(shared) > 0 {
			b := beds[r.Bed]
			result["bedVerified"] = inspectBed(join(d, "tuned", "plate_1.gcode"), str(shared[b+"_initial_layer"]), str(shared[b]))
		}
	}
	if r.Preview {
		result["plot"] = preview8(join(d, "tuned", "plate_1.gcode"), int(size9(m, r.Machine)[0]))
		return result
	}
	// Each additional slice starts from the same machine and process baseline.
	var extra strings.Builder
	if r.Compare && r.Breakdown && len(r.Changes) > 0 {
		groups := []struct {
			name string
			keys []string
		}{
			{"层高与顶底层数", []string{"layer_height", "top_shell_layers", "bottom_shell_layers"}},
			{"墙层数", []string{"wall_loops"}}, {"墙生成器", []string{"wall_generator"}},
			{"外墙速度", []string{"outer_wall_speed"}}, {"填充密度", []string{"sparse_infill_density"}},
			{"填充图案", []string{"sparse_infill_pattern"}}, {"裙边", []string{"brim_type", "brim_width"}},
			{"支撑", []string{"enable_support", "support_type", "support_interface_filament", "support_filament", "support_top_z_distance", "support_bottom_z_distance", "support_interface_spacing", "support_interface_top_layers"}}, {"接缝位置", []string{"seam_position"}},
		}
		rows := []Obj{}
		baseline := result["base"].(Obj)
		extra.WriteString("\n分项试切  |  每次只在默认工艺上应用所列一项或一组。各组相互影响，差值不能相加。\n")
		for i, g := range groups {
			changes := Obj{}
			for _, k := range g.keys {
				if val, ok := r.Changes[k]; ok {
					changes[k] = val
				}
			}
			if len(changes) == 0 {
				continue
			}
			label := fmt.Sprintf("isolate%d", i)
			func() {
				defer os.RemoveAll(join(d, label))
				defer delete(result, label)
				defer func() {
					if x := recover(); x != nil {
						rows = append(rows, Obj{"item": g.name, "error": true})
						fmt.Fprintf(&extra, "%s    未获取有效切片数据\n", g.name)
					}
				}()
				do(label, true, changes)
				a := result[label].(Obj)
				secs := a["time"].(float64) - baseline["time"].(float64)
				grams := a["grams"].(float64) - baseline["grams"].(float64)
				rows = append(rows, Obj{"item": g.name, "seconds": secs, "grams": grams, "warning": a["warning"]})
				fmt.Fprintf(&extra, "%s    %+.1f 秒    %+.3f 克    %s\n", g.name, secs, grams, str(a["warning"]))
			}()
		}
		result["effects"] = rows
		extra.WriteString("微小差异可能来自估算波动。试切无法验证强度、外观或配合公差。\n")
	}
	must(os.MkdirAll(dir, 0700))
	folder, e := os.MkdirTemp(dir, time.Now().Format("20060102-150405")+"-")
	must(e)
	path := join(folder, "Print.3mf")
	write(path, project)
	if len(r.Changes) > 0 {
		preset := Obj{"name": name, "from": "User", "type": "process", "inherits": p["name"], "version": "2.9.0.0", "print_settings_id": name, "compatible_printers": []string{str(m["name"])}}
		for k, x := range r.Changes {
			preset[k] = x
		}
		write(join(folder, "FormPrint-process.json"), dump(preset))
	}
	result["path"] = path
	result["id"] = filepath.Base(folder)
	txt := "层序  /  FormPrint    " + time.Now().Format("2006-01-02 15:04") + "\nBambu Studio " + str(result["version"]) + "\n\n" + r.Report + "\n"
	txt += "\n耗材参数重载核对  " + string(dump(result["thermal"])) + "\n"
	txt += "\nStudio 重载核对通过  " + name + "\n" + string(dump(checked)) + "\n"
	if result["bedVerified"] != nil {
		txt += fmt.Sprintf("试切热床指令已核对 %v °C，首层及后续设定 %v\n", result["bedVerified"], shared)
	}
	if r.Compare {
		for i, k := range []string{"base", "tuned"} {
			a := result[k].(Obj)
			txt += fmt.Sprintf("\n%s    %.2f 分钟    %.2f 克    换料 %v 次\n", []string{"默认工艺", "已选方案"}[i], a["time"].(float64)/60, a["grams"], a["changes"])
			for _, f := range arr(a["filaments"]) {
				it := f.(Obj)
				txt += fmt.Sprintf("  耗材 %v    %.2f 克\n", it["id"], it["total_used_g"])
			}
			if str(a["warning"]) != "" {
				txt += "切片提示  " + str(a["warning"]) + "\n"
			}
		}
	} else {
		if result["bedVerified"] == nil {
			txt += "\n未进行试切片，使用前请核实工程。\n"
		}
	}
	write(join(folder, "report.txt"), []byte("\ufeff"+strings.ReplaceAll(txt+extra.String(), "\n", "\r\n")))
	history[filepath.Base(folder)] = path
	return result
}
func verify(path string, r Req, colors, ns []string, m, p Obj, keys []string, name string) []byte {
	z, e := zip.OpenReader(path)
	must(e)
	defer z.Close()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	count := 0
	for _, f := range z.File {
		if f.Name != "Metadata/project_settings.config" && f.Name != "Metadata/model_settings.config" {
			must(w.Copy(f))
			continue
		}
		s, e := f.Open()
		must(e)
		b, e := io.ReadAll(s)
		must(e)
		s.Close()
		count++
		if f.Name == "Metadata/project_settings.config" {
			var a Obj
			must(json.Unmarshal(b, &a))
			assert(a["print_settings_id"] == p["name"], "工艺预设不匹配")
			assert(a["printer_settings_id"] == m["name"] && a["curr_bed_type"] == r.Bed && strings.EqualFold(str(a["filament_colour"]), str(colors)), "工程回读失败，请核实机型、板材和颜色")
			assert(len(arr(a["filament_settings_id"])) == len(r.Parts), "耗材数量不符")
			for i, part := range r.Parts {
				assert(arr(a["filament_settings_id"])[i] == part.Fil, "耗材预设写入失败")
			}
			if r.Machine == "X2D" {
				// Studio 2.9.2 CLI exports unsliced projects with an empty nozzle inventory.
				// Match the two standard slots produced by a real X2D slice.
				if len(arr(a["extruder_nozzle_stats"])) == 0 {
					assert(str(a["nozzle_volume_type"]) == "[Standard Standard]" && str(a["nozzle_diameter"]) == "["+r.Nozzle+" "+r.Nozzle+"]", "目前支持 X2D 同直径标准双喷嘴")
					a["extruder_nozzle_stats"] = []string{"Standard#1", "Standard#1"}
					a["extruder_nozzle_stats_new"] = a["extruder_nozzle_stats"]
					a["extruder_nozzle_count"] = []string{"1", "1"}
					a["extruder_nozzle_slot"] = []string{"0", "1"}
					a["extruder_nozzle_volume_type"] = a["nozzle_volume_type"]
					a["extruder_nozzle_diameter"] = a["nozzle_diameter"]
					b = dump(a)
				}
				assert(str(a["filament_map"]) == str(ns) && a["filament_map_mode"] == "Manual", "喷嘴映射回读失败")
			}
			apply6(r, a)
			if r.Parts[len(r.Parts)-1].Interface {
				a["wipe_tower_x"] = []string{"60"}
				a["wipe_tower_y"] = []string{"190"}
			}
			b = dump(a)
			for _, k := range keys {
				assert(str(a[k]) == str(p[k]) && slices.Contains(strings.Split(first(a["different_settings_to_system"]), ";"), k), "工程未保留调整项 "+k+"，请取消此项再试")
			}
			if len(keys) > 0 {
				parents := arr(a["inherits_group"])
				assert(len(parents) == len(r.Parts)+2, "Studio 工艺继承结构异常")
				parents[0] = p["name"]
				a["print_settings_id"] = name
				b = dump(a)
			}
		} else if r.Machine == "X2D" {
			re := regexp.MustCompile(`<metadata key="filament_map_mode" value="[^"]*"/>`)
			assert(len(re.FindAll(b, -1)) == 1, "单盘映射格式变化，暂停输出")
			b = regexp.MustCompile(`<metadata key="filament_maps" value="[^"]*"/>`).ReplaceAll(b, nil)
			b = re.ReplaceAllLiteral(b, []byte(`<metadata key="filament_map_mode" value="Manual"/>`+"\n"+`    <metadata key="filament_maps" value="`+strings.Join(ns, " ")+`"/>`))
		}
		h := f.FileHeader
		h.Flags &^= 1 << 3
		o, e := w.CreateHeader(&h)
		must(e)
		_, e = o.Write(b)
		must(e)
	}
	must(w.Close())
	assert(count == 2, "项目结构未知")
	return buf.Bytes()
}
func main() {
	home, _ := os.UserHomeDir()
	dir = join(home, "FormPrint", "Projects")
	if os.Getenv("FORMPRINT_OUT") != "" {
		dir = os.Getenv("FORMPRINT_OUT")
	}
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	must(e)
	host := l.Addr().String()
	token := fmt.Sprintf("%x", rand.Text())
	url := "http://" + host + "/" + token + "/"
	http.HandleFunc("/", func(w http.ResponseWriter, q *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				http.Error(w, fmt.Sprint(v), 400)
			}
		}()
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline' 'wasm-unsafe-eval'; style-src 'unsafe-inline'; img-src 'self' blob: data:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		prefix := "/" + token + "/"
		if q.Host != host || !strings.HasPrefix(q.URL.Path, prefix) {
			http.NotFound(w, q)
			return
		}
		op := strings.TrimPrefix(q.URL.Path, prefix)
		if op == "reader.js" || op == "occt-import-js.js" || op == "occt-import-js.wasm" {
			path, _ := os.Executable()
			file := join(filepath.Dir(path), "CAD", op)
			if op != "reader.js" {
				file = join(cadFolder(), op)
			}
			if !exists(file) {
				http.NotFound(w, q)
				return
			}
			if op == "reader.js" {
				w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self' 'unsafe-eval'; connect-src 'self'")
			}
			if op == "occt-import-js.js" || op == "reader.js" {
				w.Header().Set("Content-Type", "text/javascript")
			} else {
				w.Header().Set("Content-Type", "application/wasm")
			}
			http.ServeFile(w, q, file)
			return
		}
		if op == "" {
			w.Header().Set("Content-Type", "text/html;charset=utf-8")
			io.WriteString(w, page)
			return
		}
		assert(q.Method == "POST" && q.Header.Get("X-FormPrint") == "1" && (q.Header.Get("Origin") == "" || q.Header.Get("Origin") == "http://"+host), "请求来源错误")
		if op == "paint7" {
			mu.Lock()
			defer mu.Unlock()
			paint7(w, q)
			return
		}
		if op == "audit" || op == "recolor" {
			mu.Lock()
			defer mu.Unlock()
			d := temp()
			defer os.RemoveAll(d)
			file := join(d, "audit.3mf")
			out, e := os.Create(file)
			must(e)
			_, e = io.Copy(out, http.MaxBytesReader(w, q.Body, 1<<30))
			ce := out.Close()
			must(e)
			must(ce)
			z, e := zip.OpenReader(file)
			must(e)
			defer z.Close()
			for _, entry := range z.File {
				if !strings.EqualFold(entry.Name, "Metadata/project_settings.config") {
					continue
				}
				assert(entry.UncompressedSize64 <= 16<<20, "工艺数据过大")
				a, e := entry.Open()
				must(e)
				defer a.Close()
				b, e := io.ReadAll(io.LimitReader(a, 16<<20))
				must(e)
				var obj Obj
				must(json.Unmarshal(bytes.TrimPrefix(b, []byte{239, 187, 191}), &obj))
				assert(obj["print_settings_id"] != nil, "未找到全局工艺")
				if op == "recolor" {
					for _, entry := range z.File {
						assert(!strings.Contains(strings.ToLower(entry.Name), ".gcode"), "含已切片代码，请先另存为无切片数据的工程。")
					}
					colors := strings.Split(q.Header.Get("X-Palette"), ",")
					orig := arr(obj["filament_colour"])
					assert(len(orig) == len(colors) && len(orig) > 0 && len(orig) <= 64, "色卡数量不符")
					for i, c := range colors {
						assert(regexp.MustCompile("^[0-9a-fA-F]{6}([0-9a-fA-F]{2})?$").MatchString(c), "色值无效")
						orig[i] = "#" + c
					}
					path := join(d, "colors.3mf")
					dst, e := os.Create(path)
					must(e)
					defer dst.Close()
					zw := zip.NewWriter(dst)
					for _, item := range z.File {
						if item == entry {
							u, e := zw.Create(item.Name)
							must(e)
							_, e = u.Write(dump(obj))
							must(e)
						} else {
							must(zw.Copy(item))
						}
					}
					must(zw.Close())
					must(dst.Close())
					w.Header().Set("Content-Type", "application/octet-stream")
					http.ServeFile(w, q, path)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				must(json.NewEncoder(w).Encode(obj))
				return
			}
			panic("此文件缺少 Studio 工程参数，请另存完整 3MF 工程。")
		}
		if op == "mesh" {
			mu.Lock()
			defer mu.Unlock()
			rawImport(w, q)
			return
		}
		var r Req
		must(json.NewDecoder(http.MaxBytesReader(w, q.Body, 180<<20)).Decode(&r))
		paths(&r)
		mu.Lock()
		defer mu.Unlock()
		var val any
		switch op {
		case "cadStatus":
			val = cadReady()
		case "installCAD":
			val = installCAD()
		case "layout9":
			val = trial9(r)
		case "palette7":
			val = job7(r)
		case "choose":
			val = chooseStudio()
		case "settings":
			cc, _ := os.UserConfigDir()
			path := join(cc, "FormPrint", "prefs.json")
			prefs := Obj{}
			if exists(path) {
				prefs = load(path)
			}
			val = Obj{"studio": r.Studio, "scad": r.Scad, "root": r.Root, "out": dir, "prefs": prefs}
		case "save":
			cc, _ := os.UserConfigDir()
			path := join(cc, "FormPrint")
			must(os.MkdirAll(path, 0700))
			var prefs Obj
			must(json.Unmarshal([]byte(r.Report), &prefs))
			write(join(path, "prefs.json"), dump(prefs))
			val = true
		case "studio8":
			val = studio8()
		case "catalog":
			val = catalog(r)
		case "release":
			discard(r.Refs)
			val = true
		case "full":
			w.Header().Set("Content-Type", "model/stl")
			fullSTL(w, r.Refs)
			return
		case "drawing":
			val = drawing(r)
		case "scad":
			val = scad(r)
		case "slice":
			val = r.produce()
		case "review":
			assert(r.AllowAI, "当前为无 AI 模式。如需使用，请先在程序设置中启用可选 AI 功能。")
			val = ai(r)
		case "image":
			assert(r.AllowAI, "当前为无 AI 模式。如需使用，请先在程序设置中启用可选 AI 功能。")
			assert(r.Port > 1023 && r.Port < 65536 && len(r.Image) > 0 && len(r.Image) < 15<<20, "端口或图片大小不合适")
			val = remote(fmt.Sprintf("http://127.0.0.1:%d/generate", r.Port), Obj{"image": r.Image, "type": "stl", "texture": false, "octree_resolution": 256}, "")
		case "open":
			p := history[r.ID]
			assert(p != "" && exists(p), "找不到本次工程")
			if r.Open {
				start(program(r.Studio, "bambu-studio"), p)
			} else if runtime.GOOS == "windows" {
				start("explorer.exe", filepath.Dir(p))
			}
			val = true
		case "quit":
			release7()
			for id := range chunks {
				discard([]string{id})
			}
			go func() { time.Sleep(300 * time.Millisecond); os.Exit(0) }()
			val = true
		default:
			http.NotFound(w, q)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(dump(val))
	})
	fmt.Println("FormPrint  /  Local Print Assistant\n", url, "\nKeep this window open. Close to exit.")
	if runtime.GOOS == "windows" {
		start("rundll32.exe", "url.dll,FileProtocolHandler", url)
	}
	must(http.Serve(l, nil))
}
