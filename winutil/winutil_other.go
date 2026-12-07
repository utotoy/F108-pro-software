// F108 Studio, by czy. Vibe coded with Claude (AI).

//go:build !windows

// Stand-ins so the code compiles for tests on other systems. F108 Studio
// itself only runs on Windows.
package winutil

import "fmt"

const (
	OK, OKCancel, YesNo, RetryCancel       = 0x0, 0x1, 0x4, 0x5
	IconInfo, IconWarn, IconAsk, IconError = 0x40, 0x30, 0x20, 0x10
	DefButton2                             = 0x100
	IDOK, IDCancel, IDRetry, IDYes, IDNo   = 1, 2, 4, 6, 7
)

var fake = map[string]string{}

func HardenDLLSearch()                                   {}
func Box(title, text string, flags uintptr) int          { fmt.Println("BOX", title, text); return IDYes }
func WorkArea() (x, y, w, h int, ok bool)                { return 0, 0, 1366, 728, true }
func SetString(path, name, value string) error           { fake[path+`\`+name] = value; return nil }
func SetDWORD(path, name string, value uint32) error     { return nil }
func GetString(path, name string) (string, bool)         { v, ok := fake[path+`\`+name]; return v, ok }
func DeleteValue(path, name string) error                { delete(fake, path+`\`+name); return nil }
func DeleteKey(path string) error                        { return nil }
func Shortcut(lnk, target, args, dir, desc string) error { return nil }

func DesktopDir() (string, error)  { return "/tmp/desktop", nil }
func ProgramsDir() (string, error) { return "/tmp/programs", nil }
