// SPDX-License-Identifier: AGPL-3.0-only
package main

import "testing"

func TestThermalOverrides(t *testing.T) {
	r := Req{Parts: []Part{{Fil: "PLA", Tune: Obj{"nozzle_temperature": "225"}}, {Fil: "PETG", Tune: Obj{"fan_max_speed": "55"}}}}
	a := Obj{"inherits_group": []any{"", "", "", ""}, "filament_settings_id": []any{"PLA", "PETG"}, "different_settings_to_system": []any{"", "", "", ""}, "nozzle_temperature": []any{"220", "220", "245", "245"}, "fan_max_speed": []any{"100", "60"}}
	apply6(r, a)
	thermalCheck(r, a)
	if str(a["nozzle_temperature"]) != "[225 225 245 245]" || str(a["fan_max_speed"]) != "[100 55]" {
		t.Fatal(a)
	}
}
func TestChamber(t *testing.T) {
	a := Obj{"chamber_temperatures": []any{"0"}}
	m := Obj{"support_chamber_temp_control": "1"}
	if thermal(m, a, Req{Machine: "A1 mini"})["chamber_temperatures"] != nil {
		t.Fatal("open machine")
	}
	f := thermal(m, a, Req{Machine: "X2D"})["chamber_temperatures"].(Obj)
	if f["max"] != float64(0) {
		t.Fatal("cold profile")
	}
}
