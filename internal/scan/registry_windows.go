//go:build windows

package scan

import (
	"syscall"
	"unsafe"
)

var (
	advapi32             = syscall.NewLazyDLL("advapi32.dll")
	procRegOpenKeyExW    = advapi32.NewProc("RegOpenKeyExW")
	procRegQueryValueExW = advapi32.NewProc("RegQueryValueExW")
	procRegEnumKeyExW    = advapi32.NewProc("RegEnumKeyExW")
	procRegCloseKey      = advapi32.NewProc("RegCloseKey")
)

const (
	hkeyCurrentUser  = syscall.Handle(0x80000001)
	hkeyLocalMachine = syscall.Handle(0x80000002)
	keyRead          = 0x20019
	keyWOW64_64      = 0x0100
	keyWOW64_32      = 0x0200
)

func hiveHandle(hive string) (syscall.Handle, bool) {
	switch hive {
	case "HKCU":
		return hkeyCurrentUser, true
	case "HKLM":
		return hkeyLocalMachine, true
	}
	return 0, false
}

func openRegistryKey(hive, key string, extra uint32) (syscall.Handle, bool) {
	root, ok := hiveHandle(hive)
	if !ok {
		return 0, false
	}
	subKey, err := syscall.UTF16PtrFromString(key)
	if err != nil {
		return 0, false
	}
	var handle syscall.Handle
	r1, _, _ := procRegOpenKeyExW.Call(
		uintptr(root),
		uintptr(unsafe.Pointer(subKey)),
		0,
		uintptr(keyRead|extra),
		uintptr(unsafe.Pointer(&handle)),
	)
	if r1 != 0 {
		return 0, false
	}
	return handle, true
}

func queryRegistryString(handle syscall.Handle, value string) (string, bool) {
	name, err := syscall.UTF16PtrFromString(value)
	if err != nil {
		return "", false
	}
	var size uint32
	r1, _, _ := procRegQueryValueExW.Call(
		uintptr(handle),
		uintptr(unsafe.Pointer(name)),
		0, 0, 0,
		uintptr(unsafe.Pointer(&size)),
	)
	if r1 != 0 || size == 0 || size > 1<<20 {
		return "", false
	}
	buf := make([]uint16, size/2+1)
	r1, _, _ = procRegQueryValueExW.Call(
		uintptr(handle),
		uintptr(unsafe.Pointer(name)),
		0, 0,
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
	)
	if r1 != 0 {
		return "", false
	}
	val := syscall.UTF16ToString(buf)
	if val == "" {
		return "", false
	}
	return val, true
}

func readRegistryValue(hive, key, value string) (string, bool) {
	for _, extra := range []uint32{keyWOW64_64, 0} {
		handle, ok := openRegistryKey(hive, key, extra)
		if !ok {
			continue
		}
		defer procRegCloseKey.Call(uintptr(handle))
		if v, ok := queryRegistryString(handle, value); ok {
			return v, true
		}
	}
	return "", false
}

func readRegistrySubtreeValues(hive, key, value string) []string {
	handle, ok := openRegistryKey(hive, key, 0)
	if !ok {
		return nil
	}
	defer procRegCloseKey.Call(uintptr(handle))
	var out []string
	for index := uint32(0); ; index++ {
		nameBuf := make([]uint16, 256)
		nameLen := uint32(len(nameBuf))
		r1, _, _ := procRegEnumKeyExW.Call(
			uintptr(handle),
			uintptr(index),
			uintptr(unsafe.Pointer(&nameBuf[0])),
			uintptr(unsafe.Pointer(&nameLen)),
			0, 0, 0, 0,
		)
		if r1 != 0 {
			break // ERROR_NO_MORE_ITEMS 或其他错误
		}
		subName := syscall.UTF16ToString(nameBuf[:nameLen])
		if subName == "" {
			continue
		}
		subKey := key + `\` + subName
		if v, ok := readRegistryValue(hive, subKey, value); ok {
			out = append(out, v)
		}
	}
	return out
}

func defaultReadRegistry(hive, key, value string) (string, bool) {
	return readRegistryValue(hive, key, value)
}

func defaultReadRegistrySubtree(hive, key, value string) []string {
	return readRegistrySubtreeValues(hive, key, value)
}
