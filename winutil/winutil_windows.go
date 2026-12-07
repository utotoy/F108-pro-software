// F108 Studio, by czy. Vibe coded with Claude (AI).

// Package winutil holds the small Windows helpers shared by the app and its
// installer: safe DLL loading, message boxes, the screen work area, per-user
// registry values and Start menu / desktop shortcuts. Standard library only.
package winutil

import (
	"errors"
	"runtime"
	"syscall"
	"unsafe"
)

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	user32   = syscall.NewLazyDLL("user32.dll")
	advapi32 = syscall.NewLazyDLL("advapi32.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")
)

// HardenDLLSearch makes Windows load DLLs only from System32. Without this, a
// fake hid.dll or setupapi.dll placed next to the .exe (for example in the
// Downloads folder) could be loaded instead of the real one.
// Call it first thing in main, before any other DLL is used.
func HardenDLLSearch() {
	const loadLibrarySearchSystem32 = 0x00000800
	kernel32.NewProc("SetDefaultDllDirectories").Call(loadLibrarySearchSystem32)
	kernel32.NewProc("SetDllDirectoryW").Call(uintptr(unsafe.Pointer(utf16(""))))
}

func utf16(s string) *uint16 {
	p, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		p, _ = syscall.UTF16PtrFromString("")
	}
	return p
}

// Message box flags.
const (
	OK          = 0x0
	OKCancel    = 0x1
	YesNo       = 0x4
	RetryCancel = 0x5
	IconInfo    = 0x40
	IconWarn    = 0x30
	IconAsk     = 0x20
	IconError   = 0x10
	DefButton2  = 0x100
	IDOK        = 1
	IDCancel    = 2
	IDRetry     = 4
	IDYes       = 6
	IDNo        = 7
)

// Box shows a Windows message box and returns the button pressed.
func Box(title, text string, flags uintptr) int {
	r, _, _ := user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(utf16(text))), uintptr(unsafe.Pointer(utf16(title))), flags|0x00010000) // MB_SETFOREGROUND
	return int(r)
}

// WorkArea returns the usable screen area (taskbar excluded) of the main display.
func WorkArea() (x, y, w, h int, ok bool) {
	var r struct{ Left, Top, Right, Bottom int32 }
	res, _, _ := user32.NewProc("SystemParametersInfoW").Call(0x30, 0, uintptr(unsafe.Pointer(&r)), 0) // SPI_GETWORKAREA
	return int(r.Left), int(r.Top), int(r.Right - r.Left), int(r.Bottom - r.Top), res != 0
}

// ---- per-user registry (HKEY_CURRENT_USER only: never needs admin) ----

const (
	hkcu         = 0x80000001
	keySetValue  = 0x0002
	keyQuery     = 0x0001
	keyWrite     = 0x20006
	regSZ        = 1
	regDWORD     = 4
	errNotFound  = 2
	regOptNone   = 0
	keyWOW64_64  = 0x0100
	keyAllAccess = 0xF003F
)

func openKey(path string, access uintptr, create bool) (uintptr, error) {
	var h uintptr
	var r uintptr
	if create {
		r, _, _ = advapi32.NewProc("RegCreateKeyExW").Call(hkcu, uintptr(unsafe.Pointer(utf16(path))), 0, 0, regOptNone, access|keyWOW64_64, 0, uintptr(unsafe.Pointer(&h)), 0)
	} else {
		r, _, _ = advapi32.NewProc("RegOpenKeyExW").Call(hkcu, uintptr(unsafe.Pointer(utf16(path))), 0, access|keyWOW64_64, uintptr(unsafe.Pointer(&h)))
	}
	if r != 0 {
		return 0, syscall.Errno(r)
	}
	return h, nil
}

func closeKey(h uintptr) { advapi32.NewProc("RegCloseKey").Call(h) }

// SetString writes a text value under HKEY_CURRENT_USER\path.
func SetString(path, name, value string) error {
	h, err := openKey(path, keyWrite, true)
	if err != nil {
		return err
	}
	defer closeKey(h)
	v, err := syscall.UTF16FromString(value)
	if err != nil {
		return err
	}
	r, _, _ := advapi32.NewProc("RegSetValueExW").Call(h, uintptr(unsafe.Pointer(utf16(name))), 0, regSZ, uintptr(unsafe.Pointer(&v[0])), uintptr(len(v)*2))
	if r != 0 {
		return syscall.Errno(r)
	}
	return nil
}

// SetDWORD writes a number value under HKEY_CURRENT_USER\path.
func SetDWORD(path, name string, value uint32) error {
	h, err := openKey(path, keyWrite, true)
	if err != nil {
		return err
	}
	defer closeKey(h)
	r, _, _ := advapi32.NewProc("RegSetValueExW").Call(h, uintptr(unsafe.Pointer(utf16(name))), 0, regDWORD, uintptr(unsafe.Pointer(&value)), 4)
	if r != 0 {
		return syscall.Errno(r)
	}
	return nil
}

// GetString reads a text value; ok is false when it doesn't exist.
func GetString(path, name string) (string, bool) {
	h, err := openKey(path, keyQuery, false)
	if err != nil {
		return "", false
	}
	defer closeKey(h)
	var typ, size uint32
	q := advapi32.NewProc("RegQueryValueExW")
	if r, _, _ := q.Call(h, uintptr(unsafe.Pointer(utf16(name))), 0, uintptr(unsafe.Pointer(&typ)), 0, uintptr(unsafe.Pointer(&size))); r != 0 || typ != regSZ || size == 0 || size > 64<<10 {
		return "", false
	}
	buf := make([]uint16, size/2+1)
	if r, _, _ := q.Call(h, uintptr(unsafe.Pointer(utf16(name))), 0, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size))); r != 0 {
		return "", false
	}
	return syscall.UTF16ToString(buf), true
}

// DeleteValue removes a value; a missing value is not an error.
func DeleteValue(path, name string) error {
	h, err := openKey(path, keySetValue, false)
	if err != nil {
		return nil
	}
	defer closeKey(h)
	r, _, _ := advapi32.NewProc("RegDeleteValueW").Call(h, uintptr(unsafe.Pointer(utf16(name))))
	if r != 0 && r != errNotFound {
		return syscall.Errno(r)
	}
	return nil
}

// DeleteKey removes an (empty-of-subkeys) key; a missing key is not an error.
func DeleteKey(path string) error {
	r, _, _ := advapi32.NewProc("RegDeleteKeyExW").Call(hkcu, uintptr(unsafe.Pointer(utf16(path))), keyWOW64_64, 0)
	if r != 0 && r != errNotFound {
		return syscall.Errno(r)
	}
	return nil
}

// ---- shortcuts (.lnk) through the Windows Shell's own COM object ----

type comGUID struct {
	D1     uint32
	D2, D3 uint16
	D4     [8]byte
}

var (
	clsidShellLink  = comGUID{0x00021401, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidIShellLinkW  = comGUID{0x000214F9, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidIPersistFile = comGUID{0x0000010B, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
)

type comObj struct{ vtbl *[32]uintptr }

func (o *comObj) call(i int, args ...uintptr) uintptr {
	r, _, _ := syscall.SyscallN(o.vtbl[i], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return r
}

// Shortcut creates (or replaces) a .lnk file pointing at target.
func Shortcut(lnkPath, target, args, workDir, description string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := ole32.NewProc("CoInitializeEx").Call(0, 0x2) // COINIT_APARTMENTTHREADED
	if hr == 0 || hr == 1 {
		defer ole32.NewProc("CoUninitialize").Call()
	}
	var link *comObj
	if r, _, _ := ole32.NewProc("CoCreateInstance").Call(uintptr(unsafe.Pointer(&clsidShellLink)), 0, 1, uintptr(unsafe.Pointer(&iidIShellLinkW)), uintptr(unsafe.Pointer(&link))); r != 0 || link == nil {
		return errors.New("couldn't create a shortcut")
	}
	defer link.call(2)                                        // Release
	link.call(20, uintptr(unsafe.Pointer(utf16(target))))     // SetPath
	link.call(11, uintptr(unsafe.Pointer(utf16(args))))       // SetArguments
	link.call(9, uintptr(unsafe.Pointer(utf16(workDir))))     // SetWorkingDirectory
	link.call(7, uintptr(unsafe.Pointer(utf16(description)))) // SetDescription
	link.call(17, uintptr(unsafe.Pointer(utf16(target))), 0)  // SetIconLocation
	var file *comObj
	if r := link.call(0, uintptr(unsafe.Pointer(&iidIPersistFile)), uintptr(unsafe.Pointer(&file))); r != 0 || file == nil {
		return errors.New("couldn't save the shortcut")
	}
	defer file.call(2)
	if r := file.call(6, uintptr(unsafe.Pointer(utf16(lnkPath))), 1); r != 0 { // Save
		return errors.New("couldn't save the shortcut")
	}
	return nil
}

// ---- known folders (follows OneDrive or other redirection) ----

var (
	folderDesktop  = comGUID{0xB4BFCC3A, 0xDB2C, 0x424C, [8]byte{0xB0, 0x29, 0x7F, 0xE9, 0x9A, 0x87, 0xC6, 0x41}}
	folderPrograms = comGUID{0xA77F5D77, 0x2E2B, 0x44C3, [8]byte{0xA6, 0xA2, 0xAB, 0xA6, 0x01, 0x05, 0x4A, 0x51}}
)

func knownFolder(id *comGUID) (string, error) {
	var p *uint16
	r, _, _ := syscall.NewLazyDLL("shell32.dll").NewProc("SHGetKnownFolderPath").Call(uintptr(unsafe.Pointer(id)), 0, 0, uintptr(unsafe.Pointer(&p)))
	if r != 0 || p == nil {
		return "", errors.New("folder not found")
	}
	defer ole32.NewProc("CoTaskMemFree").Call(uintptr(unsafe.Pointer(p)))
	return syscall.UTF16ToString(unsafe.Slice(p, 32768)), nil
}

// DesktopDir is the user's real Desktop folder.
func DesktopDir() (string, error) { return knownFolder(&folderDesktop) }

// ProgramsDir is the user's Start menu Programs folder.
func ProgramsDir() (string, error) { return knownFolder(&folderPrograms) }
