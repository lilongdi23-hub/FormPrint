// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"bufio"
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"strconv"
	"strings"
	"time"
)

func studio8() Obj {
	for _, base := range []string{os.Getenv("APPDATA"), os.Getenv("LOCALAPPDATA")} {
		if base == "" {
			continue
		}
		file := join(base, "BambuStudio", "BambuStudio.conf")
		info, e := os.Stat(file)
		if e != nil || info.Size() > 32<<20 {
			continue
		}
		a := load(file)
		for _, key := range []string{"presets", "app"} {
			p, _ := a[key].(Obj)
			names := arr(p["filaments"])
			if key == "app" {
				names = arr(p["filament_presets"])
			}
			colors := arr(p["filament_colors"])
			if s, ok := p["filament_colors"].(string); ok && s != "" {
				for _, v := range strings.Split(s, ",") {
					colors = append(colors, strings.TrimSpace(v))
				}
			}
			if len(names) > 0 && len(names) == len(colors) && len(names) <= 256 {
				return Obj{"filament_settings_id": names, "filament_colour": colors, "source": "Studio " + key + " · " + info.ModTime().Format(time.DateTime)}
			}
		}
	}
	panic("未找到可配对的 Studio 本地耗材和颜色。请在 Studio 同步并保存项目，再从 3MF 读取。")
}

type frame8 struct {
	Layer            int
	Z                string
	Pixels           []byte
	Support, Contact int
}

func preview8(file string, widths ...int) Obj {
	size := 256
	if len(widths) > 0 {
		size = widths[0]
	}
	f, e := os.Open(file)
	must(e)
	defer f.Close()
	s := bufio.NewScanner(f)
	s.Buffer(make([]byte, 65536), 8<<20)
	pal := color.Palette{color.RGBA{245, 248, 248, 255}, color.RGBA{55, 83, 105, 255}, color.RGBA{227, 135, 27, 255}, color.RGBA{155, 50, 201, 255}, color.RGBA{173, 185, 189, 255}}
	project := len(widths) > 1
	depth := size
	if project {
		depth = widths[1]
	}
	pal = append(pal, color.RGBA{0, 151, 122, 255})
	var tower, object box9
	foot := map[int]bool{}
	var frames []frame8
	var best, cur frame8
	var img *image.Paletted
	step := 1
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	totalS, totalC := 0, 0
	finish := func() {
		if img == nil || project {
			return
		}
		totalS += cur.Support
		totalC += cur.Contact
		top := best.Layer == 0 || cur.Contact > best.Contact || cur.Contact == best.Contact && cur.Support > best.Support
		keep := (cur.Layer-1)%step == 0
		if !keep && !top {
			return
		}
		var b bytes.Buffer
		must(enc.Encode(&b, img))
		cur.Pixels = b.Bytes()
		if top {
			best = cur
		}
		if keep {
			frames = append(frames, cur)
		}
		if len(frames) > 120 {
			step *= 2
			out := frames[:0]
			for i, v := range frames {
				if i%2 == 0 {
					out = append(out, v)
				}
			}
			frames = out
		}
	}
	x, y := 0., 0.
	role := uint8(0)
	relative := false
	for s.Scan() {
		l := strings.TrimSpace(s.Text())
		if l == "; CHANGE_LAYER" {
			finish()
			cur = frame8{Layer: cur.Layer + 1}
			if img == nil || !project {
				img = image.NewPaletted(image.Rect(0, 0, size*2, depth*2), pal)
			}
			role = 0
			continue
		}
		if strings.HasPrefix(l, "; Z_HEIGHT:") {
			cur.Z = strings.TrimSpace(strings.TrimPrefix(l, "; Z_HEIGHT:"))
			continue
		}
		if strings.HasPrefix(l, "; FEATURE:") {
			v := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(l, "; FEATURE:")))
			switch {
			case strings.Contains(v, "support") && strings.Contains(v, "interface"):
				role = 3
			case strings.Contains(v, "support"):
				role = 2
			case strings.Contains(v, "tower"):
				role = 5
			case v == "brim" || v == "skirt":
				role = 4
			case v == "custom" || v == "travel":
				role = 0
			default:
				role = 1
			}
			continue
		}
		if img == nil || len(l) < 2 || l[0] != 'G' {
			continue
		}
		fields := strings.Fields(strings.SplitN(l, ";", 2)[0])
		switch fields[0] {
		case "G90":
			relative = false
			continue
		case "G91":
			relative = true
			continue
		case "G0", "G1", "G2", "G3":
		default:
			continue
		}
		px, py := x, y
		extrude := false
		for _, p := range fields[1:] {
			if len(p) < 2 {
				continue
			}
			n, err := strconv.ParseFloat(p[1:], 64)
			if err != nil || math.Abs(n) > 5000 || math.IsNaN(n) {
				continue
			}
			switch p[0] {
			case 'X':
				x = n
				if relative {
					x += px
				}
			case 'Y':
				y = n
				if relative {
					y += py
				}
			case 'E':
				extrude = n > 0
			}
		}
		if !extrude || role == 0 || x == px && y == py || x < 0 || y < 0 || px < 0 || py < 0 || max(x, y, px, py) > float64(size) {
			continue
		}
		if role == 2 {
			cur.Support++
		}
		if role == 3 {
			cur.Contact++
		}
		n := max(1, int(math.Ceil(2*max(math.Abs(x-px), math.Abs(y-py)))))
		for j := 0; j <= n; j++ {
			t := float64(j) / float64(n)
			u, v := int(2*(px+(x-px)*t)), depth*2-1-int(2*(py+(y-py)*t))
			if project {
				if role == 1 && cur.Layer == 1 {
					foot[u+v*size*2] = true
				}
				if role == 5 {
					tower.add([3]float64{float64(u) / 2, float64(v) / 2, 0})
				} else if role < 4 {
					object.add([3]float64{float64(u) / 2, float64(v) / 2, 0})
				}
			}
			img.SetColorIndex(u, v, role)
		}
	}
	must(s.Err())
	finish()
	if project {
		assert(img != nil && object.n > 0, "无法识别模型路径")
		var b bytes.Buffer
		must(enc.Encode(&b, img))
		result := Obj{"image": b.Bytes(), "foot": float64(len(foot)) / 4, "layers": cur.Layer, "tower": tower.n > 0}
		if tower.n > 0 {
			gap := func(i int) float64 { return max(0, tower.lo[i]-object.hi[i], object.lo[i]-tower.hi[i]) }
			result["clearance"] = math.Hypot(gap(0), gap(1))
		}
		return result
	}
	assert(best.Layer > 0, "未识别 Studio 分层标记")
	idx := 0
	for idx < len(frames) && frames[idx].Layer < best.Layer {
		idx++
	}
	if idx == len(frames) || frames[idx].Layer != best.Layer {
		frames = append(frames, frame8{})
		copy(frames[idx+1:], frames[idx:])
		frames[idx] = best
	}
	return Obj{"frames": frames, "focus": idx, "layers": cur.Layer, "support": totalS, "contact": totalC}
}
