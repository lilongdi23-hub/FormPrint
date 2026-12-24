// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func clean(p string) string {
	p = strings.Trim(strings.TrimSpace(p), "\"")
	for _, key := range []string{"APPDATA", "LOCALAPPDATA", "PROGRAMFILES", "USERPROFILE", "ProgramFiles", "AppData", "LocalAppData"} {
		if v := os.Getenv(key); v != "" {
			p = strings.ReplaceAll(p, "%"+key+"%", v)
		}
	}
	if p == "" {
		return ""
	}
	return filepath.Clean(p)
}
func locate(user string) string {
	chosen := clean(user)
	if chosen != "" {
		if strings.EqualFold(filepath.Base(chosen), "bambu-studio.exe") && exists(chosen) {
			return chosen
		}
		if runtime.GOOS != "windows" && filepath.Base(chosen) == "bambu-studio" && exists(chosen) {
			return chosen
		}
		if p := pick(join(chosen, "bambu-studio.exe"), join(chosen, "bin", "bambu-studio.exe")); p != "" {
			return p
		}
	}
	if p := pick(os.Getenv("BAMBU"), runningStudio()); p != "" {
		return p
	}
	for _, prefix := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramW6432"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LOCALAPPDATA")} {
		if prefix == "" {
			continue
		}
		for _, n := range []string{"Bambu Studio", "BambuStudio", join("Programs", "Bambu Studio"), join("Programs", "BambuStudio")} {
			if p := pick(join(prefix, n, "bambu-studio.exe")); p != "" {
				return p
			}
		}
	}
	return ""
}
func roots(r Req) []string {
	var list []string
	seen := map[string]bool{}
	add := func(s string) {
		if s == "" {
			return
		}
		s = clean(s)
		if strings.HasSuffix(strings.ToLower(s), ".json") || strings.HasSuffix(strings.ToLower(s), ".exe") {
			s = filepath.Dir(s)
		}
		if base := strings.ToLower(filepath.Base(s)); base == "machine" || base == "process" || base == "filament" {
			s = filepath.Dir(s)
		}
		for _, d := range []string{s, join(s, "BBL"), join(s, "profiles", "BBL"), join(s, "resources", "profiles", "BBL"), join(s, "system", "BBL")} {
			if filepath.IsAbs(d) && !seen[d] && strings.EqualFold(filepath.Base(d), "BBL") {
				list = append(list, d)
				seen[d] = true
			}
		}
	}
	add(r.Root)
	add(os.Getenv("BBL"))
	if r.Studio != "" {
		d := filepath.Dir(r.Studio)
		add(d)
		if strings.EqualFold(filepath.Base(d), "bin") {
			add(filepath.Dir(d))
		}
	}
	for _, v := range []string{"APPDATA", "LOCALAPPDATA"} {
		if base := os.Getenv(v); base != "" {
			for _, n := range []string{"BambuStudio", "Bambu Studio", "BambuStudioBeta"} {
				add(join(base, n, "system", "BBL"))
			}
		}
	}
	return list
}
func validRoot(r Req) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	name := "Bambu Lab " + r.Machine + " " + r.Nozzle + " nozzle"
	if !exists(join(r.Root, "machine", name+".json")) {
		return false
	}
	m, _ := r.machine()
	a := r.profile("filament", first(m["default_filament_profile"]), 0)
	return compatible(a, m) && m["name"] == name
}
func paths(r *Req) {
	r.Studio = locate(r.Studio)
	r.Scad = clean(r.Scad)
	if r.Scad == "" {
		pf := os.Getenv("ProgramFiles")
		r.Scad = pick(os.Getenv("OPENSCAD"), join(pf, "OpenSCAD", "openscad.com"), join(pf, "OpenSCAD", "openscad.exe"))
	}
	if r.Machine == "" {
		return
	}
	for _, p := range roots(*r) {
		r.Root = p
		if validRoot(*r) {
			return
		}
	}
	r.Root = ""
}
func names(root string) []string {
	var result []string
	{
		entries, e := os.ReadDir(join(root, "filament"))
		must(e)
		for _, a := range entries {
			if a.IsDir() {
				sub, _ := os.ReadDir(join(root, "filament", a.Name()))
				for _, ent := range sub {
					if !ent.IsDir() {
						result = append(result, ent.Name())
					}
				}
			} else {
				result = append(result, a.Name())
			}
		}
	}
	return result
}
