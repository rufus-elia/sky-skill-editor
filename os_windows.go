package main

import (
	"errors"
	"os/exec"
	"syscall"
	"unsafe"
)

func regString(root syscall.Handle, path, name string) string {
	p, _ := syscall.UTF16PtrFromString(path)
	n, _ := syscall.UTF16PtrFromString(name)
	var h syscall.Handle
	if syscall.RegOpenKeyEx(root, p, 0, syscall.KEY_READ, &h) != nil {
		return ""
	}
	defer syscall.RegCloseKey(h)
	var typ uint32
	buf := make([]uint16, 1024)
	size := uint32(len(buf) * 2)
	if syscall.RegQueryValueEx(h, n, nil, &typ, (*byte)(unsafe.Pointer(&buf[0])), &size) != nil {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

func steamRoots() []string {
	var out []string
	for _, s := range []string{
		regString(syscall.HKEY_CURRENT_USER, `Software\Valve\Steam`, "SteamPath"),
		regString(syscall.HKEY_LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Valve\Steam`, "InstallPath"),
		`C:\Program Files (x86)\Steam`,
	} {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func openFolder(dir string) error { return exec.Command("explorer.exe", dir).Start() }

func isLocked(err error) bool {
	var e syscall.Errno
	return errors.As(err, &e) && (e == 32 || e == 33 || e == 1224)
}

func alert(msg string) {
	t, _ := syscall.UTF16PtrFromString("Sky Skill Editor")
	m, _ := syscall.UTF16PtrFromString(msg)
	syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), 0x30)
}
