// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

func hide(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }
func runningStudio() string {
	snapshot, e := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if e != nil {
		return ""
	}
	defer syscall.CloseHandle(snapshot)
	var p syscall.ProcessEntry32
	p.Size = uint32(unsafe.Sizeof(p))
	for e = syscall.Process32First(snapshot, &p); e == nil; e = syscall.Process32Next(snapshot, &p) {
		if !strings.EqualFold(syscall.UTF16ToString(p.ExeFile[:]), "bambu-studio.exe") {
			continue
		}
		h, err := syscall.OpenProcess(0x1000, false, p.ProcessID)
		if err != nil {
			continue
		}
		var path [32768]uint16
		n := uint32(len(path))
		ok, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("QueryFullProcessImageNameW").Call(uintptr(h), 0, uintptr(unsafe.Pointer(&path[0])), uintptr(unsafe.Pointer(&n)))
		syscall.CloseHandle(h)
		if ok != 0 {
			return syscall.UTF16ToString(path[:n])
		}
	}
	return ""
}

type openFileName struct {
	Size                            uint32
	Owner, Instance                 uintptr
	Filter, Custom                  *uint16
	MaxCustom, Index                uint32
	File                            *uint16
	MaxFile                         uint32
	TitleFile                       *uint16
	MaxTitle                        uint32
	Dir, Title                      *uint16
	Flags                           uint32
	Offset, Ext                     uint16
	DefaultExt                      *uint16
	Param, Hook, Template, Reserved uintptr
	Reserved2, FlagsEx              uint32
}

func chooseStudio() string {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	file := make([]uint16, 32768)
	title, _ := syscall.UTF16PtrFromString("选择 Bambu Studio 安装目录中的 bambu-studio.exe")
	var filter []uint16
	for _, c := range "Bambu Studio (bambu-studio.exe)\x00bambu-studio.exe\x00\x00" {
		filter = append(filter, uint16(c))
	}
	a := openFileName{Title: title, File: &file[0], MaxFile: uint32(len(file)), Flags: 0x1000 | 0x800 | 8 | 0x80000, Index: 1, Filter: &filter[0]}
	a.Size = uint32(unsafe.Sizeof(a))
	ok, _, _ := syscall.NewLazyDLL("comdlg32.dll").NewProc("GetOpenFileNameW").Call(uintptr(unsafe.Pointer(&a)))
	if ok == 0 {
		return ""
	}
	return syscall.UTF16ToString(file)
}
