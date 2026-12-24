// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"bytes"
	"math"
	"strconv"
)

type cross7 struct {
	pts       [][3]float64
	low, high float64
	step      float64
	disabled  bool
	sections  [48][][2][3]float64
	size      int
}

func (s *cross7) vertex(b []byte) {
	if s.disabled {
		return
	}
	var p [3]float64
	for i, k := range []string{"x", "y", "z"} {
		l, r := attr7(b, k)
		if l < 0 {
			s.disabled = true
			return
		}
		v, e := strconv.ParseFloat(string(b[l:r]), 64)
		if e != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			s.disabled = true
			return
		}
		p[i] = v
	}
	if len(s.pts) == 0 {
		s.low = p[2]
		s.high = p[2]
	}
	s.low = math.Min(s.low, p[2])
	s.high = math.Max(s.high, p[2])
	s.pts = append(s.pts, p)
}
func (s *cross7) face(indices [3]int) {
	if s.disabled {
		return
	}
	s.step = (s.high - s.low) / 48
	if s.step <= 0 {
		s.disabled = true
		return
	}
	a, b, c := s.pts[indices[0]][2], s.pts[indices[1]][2], s.pts[indices[2]][2]
	start := int(math.Ceil((min(a, b, c)-s.low)/s.step - .473))
	for j := max(0, start); j < 48; j++ {
		z := s.low + (float64(j)+.473)*s.step
		if z >= max(a, b, c) {
			break
		}
		var pair [2][3]float64
		n := 0
		for i, l := range indices {
			r := indices[(i+1)%3]
			p, q := s.pts[l], s.pts[r]
			if (p[2] > z) == (q[2] > z) {
				continue
			}
			f := (z - p[2]) / (q[2] - p[2])
			pair[n] = [3]float64{float64(min(l, r)*10000001 + max(l, r)), p[0] + f*(q[0]-p[0]), p[1] + f*(q[1]-p[1])}
			n++
		}
		if n == 2 {
			s.sections[j] = append(s.sections[j], pair)
			s.size++
		}
		if s.size > 750000 {
			s.disabled = true
			return
		}
	}
}
func (s *cross7) report(nozzle float64) Obj {
	if s.disabled {
		return nil
	}
	total := 0
	levels := []int{}
	narrow := 1e6
	for j, section := range s.sections {
		edges := map[float64][]float64{}
		points := map[float64][3]float64{}
		for _, pair := range section {
			for i, p := range pair {
				edges[p[0]] = append(edges[p[0]], pair[1-i][0])
				points[p[0]] = p
			}
		}
		risky := false
		for id := range edges {
			stack := []float64{id}
			x, y, X, Y := 1e9, 1e9, -1e9, -1e9
			cnt := 0
			closed := true
			for len(stack) > 0 {
				key := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				next, ok := edges[key]
				if !ok {
					continue
				}
				if len(next) != 2 {
					closed = false
				}
				delete(edges, key)
				p := points[key]
				x = min(x, p[1])
				X = max(X, p[1])
				y = min(y, p[2])
				Y = max(Y, p[2])
				cnt++
				stack = append(stack, next...)
			}
			width := min(X-x, Y-y)
			if closed && cnt >= 5 && width > .01 && width < 1.25*nozzle {
				risky = true
				total++
				narrow = min(narrow, width)
			}
		}
		if risky {
			levels = append(levels, int(math.Round((float64(j)+.473)*s.step)))
		}
	}
	if total == 0 {
		narrow = 0
	}
	return Obj{"total": total, "levels": levels, "min": math.Round(narrow*100) / 100, "height": math.Round((s.high-s.low)*100) / 100}
}
func noScale7(f []byte) bool {
	if !bytes.Contains(f, []byte("unit=\"millimeter\"")) {
		return false
	}
	for _, line := range bytes.Split(f, []byte("\n")) {
		if l, r := attr7(line, "transform"); l >= 0 && !bytes.HasPrefix(line[l:r], []byte("1 0 0 0 1 0 0 0 1 ")) {
			return false
		}
	}
	return true
}
