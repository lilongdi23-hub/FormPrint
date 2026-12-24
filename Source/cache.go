// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"encoding/xml"
	"io"
	"math"
	"net/http"
	"os"
)

type block struct {
	file   string
	offset int64
	n      int
}

var chunks = map[string]block{}

type spool struct {
	path   string
	w      *bufio.Writer
	offset int64
	ids    []string
	budget int
}
type detector struct {
	paint bool
	tail  []byte
}

func (d *detector) Write(p []byte) (int, error) {
	if !d.paint {
		b := append(d.tail, p...)
		for _, s := range []string{"paint_color=", "mmu_segmentation=", "p1=", "texture2dgroup"} {
			if bytes.Contains(b, []byte(s)) {
				d.paint = true
				break
			}
		}
		d.tail = append(b[:0], b[max(0, len(b)-24):]...)
	}
	return len(p), nil
}
func parseDoc(f *zip.File, remaining *int64, paint *bool) *doc3 {
	assert(f != nil && f.UncompressedSize64 <= uint64(*remaining), "模型文件缺失或展开后超过 3 GiB")
	*remaining -= int64(f.UncompressedSize64)
	a, e := f.Open()
	must(e)
	defer a.Close()
	d := &detector{paint: *paint}
	var doc doc3
	rd := bufio.NewReaderSize(io.TeeReader(a, d), 256<<10)
	must(xml.NewDecoder(rd).Decode(&doc))
	_, e = io.Copy(io.Discard, rd)
	must(e)
	*paint = d.paint
	return &doc
}
func rawImport(w http.ResponseWriter, q *http.Request) {
	f, e := os.CreateTemp("", "fp-model-*.3mf")
	must(e)
	defer os.Remove(f.Name())
	defer f.Close()
	n, e := io.Copy(f, http.MaxBytesReader(w, q.Body, 1<<30))
	must(e)
	z, e := zip.NewReader(f, n)
	must(e)
	out, e := os.CreateTemp("", "fp-geometry-*.bin")
	must(e)
	s := &spool{path: out.Name(), w: bufio.NewWriterSize(out, 1<<20), budget: 160000}
	ok := false
	defer func() {
		out.Close()
		if !ok || len(s.ids) == 0 {
			os.Remove(s.path)
			for _, id := range s.ids {
				delete(chunks, id)
			}
		}
	}()
	val := extract(z, num(q.Header.Get("X-Plate")), s)
	must(s.w.Flush())
	must(out.Close())
	w.Header().Set("Content-Type", "application/json")
	_, e = w.Write(dump(val))
	ok = e == nil
}
func discard(ids []string) {
	files := map[string]bool{}
	for _, id := range ids {
		if b, ok := chunks[id]; ok {
			files[b.file] = true
			delete(chunks, id)
		}
	}
	for _, b := range chunks {
		delete(files, b.file)
	}
	for f := range files {
		os.Remove(f)
	}
}
func fullSTL(w io.Writer, ids []string) {
	var h [84]byte
	n := 0
	for _, id := range ids {
		b, ok := chunks[id]
		assert(ok, "模型缓存不可用，请重新导入")
		n += b.n
		assert(n <= 20000000, "单个分色组超过 2000 万面")
	}
	binary.LittleEndian.PutUint32(h[80:], uint32(n))
	_, e := w.Write(h[:])
	must(e)
	var file *os.File
	defer func() {
		if file != nil {
			file.Close()
		}
	}()
	for _, id := range ids {
		b := chunks[id]
		if file == nil || file.Name() != b.file {
			if file != nil {
				file.Close()
			}
			file, e = os.Open(b.file)
			must(e)
		}
		_, e := file.Seek(b.offset, 0)
		must(e)
		_, e = io.CopyN(w, file, int64(50*b.n))
		must(e)
	}
}
func materialize(file string, ids []string) {
	f, e := os.Create(file)
	must(e)
	defer f.Close()
	fullSTL(f, ids)
	must(f.Close())
}
func (s *spool) mesh(o *obj3, m matrix, unit float64) Obj {
	n := len(o.F)
	id := rand.Text()
	s.ids = append(s.ids, id)
	chunks[id] = block{s.path, s.offset, n}
	s.offset += int64(n) * 50
	count := min(n, max(4, min(70000, s.budget)))
	s.budget -= count
	points := make([]byte, 0, count*36)
	lo := [3]float64{1e20, 1e20, 1e20}
	hi := [3]float64{-1e20, -1e20, -1e20}
	mirror := m.mirror()
	var buf [50]byte
	var area, bottom, over, baseOver float64
	for i, t := range o.F {
		if mirror {
			t.B, t.C = t.C, t.B
		}
		var p [9]float64
		for j, k := range [3]int{t.A, t.B, t.C} {
			assert(k >= 0 && k < len(o.V), "三角面索引无效")
			v := o.V[k]
			for c := 0; c < 3; c++ {
				x := unit*(v.X*m[0][c]+v.Y*m[1][c]+v.Z*m[2][c]) + m[3][c]
				assert(math.Abs(x) < 1e8, "3MF 坐标异常")
				if c == 2 && x < lo[c]-.015 {
					bottom = 0
					baseOver = 0
				}
				lo[c] = min(lo[c], x)
				hi[c] = max(hi[c], x)
				p[3*j+c] = x
				binary.LittleEndian.PutUint32(buf[12+(3*j+c)*4:], math.Float32bits(float32(x)))
			}
		}
		a, b, c := p[3]-p[0], p[4]-p[1], p[5]-p[2]
		d, e, f := p[6]-p[0], p[7]-p[1], p[8]-p[2]
		x, y, z := b*f-c*e, c*d-a*f, a*e-b*d
		norm := math.Sqrt(x*x + y*y + z*z)
		area += norm / 2
		floor := max(p[2], p[5], p[8]) <= lo[2]+.015
		if floor {
			bottom += math.Abs(z) / 2
		}
		if z < -.7071*norm {
			over += norm / 2
			if floor {
				baseOver += norm / 2
			}
		}
		for k, v := range [3]float64{x, y, z} {
			binary.LittleEndian.PutUint32(buf[4*k:], math.Float32bits(float32(v/max(norm, 1e-30))))
		}
		_, err := s.w.Write(buf[:])
		must(err)
		if i*count/n != (i+1)*count/n {
			points = append(points, buf[12:48]...)
		}
	}
	return Obj{"id": id, "n": n, "points": points, "min": lo, "max": hi, "area": area, "bottom": bottom, "over": over, "baseOver": baseOver}
}
