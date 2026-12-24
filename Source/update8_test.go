// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"os"
	"strings"
	"testing"
)

func TestPreview8(t *testing.T) {
	p := join(t.TempDir(), "p.gcode")
	write(p, []byte(strings.Repeat("; CHANGE_LAYER\n; Z_HEIGHT: 0.2\n; FEATURE: Support\nG0 X10 Y10\nG1 X20 E1\n", 130)+"; CHANGE_LAYER\n; FEATURE: Support interface\nG1 X12 Y12 E2\n"))
	a := preview8(p)
	frames := a["frames"].([]frame8)
	if a["support"] != 130 || a["contact"] != 1 || frames[a["focus"].(int)].Layer != 131 || len(frames) > 121 {
		t.Fatal("preview")
	}
}
func TestStudio8(t *testing.T) {
	root := t.TempDir()
	t.Setenv("APPDATA", root)
	t.Setenv("LOCALAPPDATA", "")
	must(os.Mkdir(join(root, "BambuStudio"), 0700))
	p := join(root, "BambuStudio", "BambuStudio.conf")
	write(p, []byte(`{"presets":{"filaments":["PLA","PETG"],"filament_colors":"#012345,#987654"},"other":"private"}`))
	if a := studio8(); len(a) != 3 || len(arr(a["filament_colour"])) != 2 || a["other"] != nil {
		t.Fatal("palette")
	}
	write(p, []byte(`{"presets":{"filaments":["PLA","PETG"],"filament_colors":"#012345"}}`))
	mustStop7(t, func() { studio8() })
}
