// F108 Studio, by czy. Vibe coded with Claude (AI).

// F108 Studio Setup: installs the app for the current Windows user.
//
//   - No admin rights: everything goes under %LOCALAPPDATA% and HKEY_CURRENT_USER.
//   - Adds Start menu and desktop shortcuts and an entry in Settings > Apps,
//     so it can be uninstalled the normal way.
//   - The only thing the app needs is Microsoft Edge (built into Windows 10/11).
//     If it's missing, Setup offers Microsoft's own download page; it never
//     downloads or runs anything itself.
//
// Run with /uninstall to remove it (that's what Settings > Apps does).
package main

import (
	_ "embed"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"f108studio/winutil"
)

//go:embed payload/F108Studio.exe
var appExe []byte

const (
	appName    = "F108 Studio"
	version    = "1.1.0"
	publisher  = "czy"
	uninstKey  = `Software\Microsoft\Windows\CurrentVersion\Uninstall\F108Studio`
	runKey     = `Software\Microsoft\Windows\CurrentVersion\Run`
	edgeDLPage = "https://www.microsoft.com/edge/download"
)

func installDir() (string, error) {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" || !filepath.IsAbs(base) {
		return "", errors.New("Windows didn't say where your app folder is")
	}
	return filepath.Join(base, "Programs", appName), nil
}

func say(text string, flags uintptr) int { return winutil.Box(appName+" Setup", text, flags) }

func edgeInstalled() bool {
	for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
		if b := os.Getenv(env); b != "" {
			if _, err := os.Stat(filepath.Join(b, `Microsoft\Edge\Application\msedge.exe`)); err == nil {
				return true
			}
			if _, err := os.Stat(filepath.Join(b, `Google\Chrome\Application\chrome.exe`)); err == nil {
				return true
			}
		}
	}
	return false
}

func openPage(u string) {
	if c := exec.Command("rundll32", "url.dll,FileProtocolHandler", u); c.Start() == nil {
		c.Process.Release()
	}
}

// writeFile replaces a file, asking the user to close the app if it's in use.
func writeFile(path string, data []byte) error {
	for {
		tmp := path + ".new"
		err := os.WriteFile(tmp, data, 0o755)
		if err == nil {
			if err = os.Rename(tmp, path); err == nil {
				return nil
			}
			os.Remove(tmp)
		}
		if say("F108 Studio seems to be open, so it can't be updated.\n\nClose its window, then click Retry.", winutil.RetryCancel|winutil.IconWarn) != winutil.IDRetry {
			return errors.New("cancelled")
		}
	}
}

func copySelf(dst string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if strings.EqualFold(filepath.Clean(self), filepath.Clean(dst)) {
		return nil
	}
	data, err := os.ReadFile(self)
	if err != nil {
		return err
	}
	return writeFile(dst, data)
}

func install() {
	dir, err := installDir()
	if err != nil {
		say(err.Error(), winutil.IconError)
		return
	}
	prev, installed := winutil.GetString(uninstKey, "DisplayVersion")
	q := "Install F108 Studio " + version + "?\n\nIt installs for your Windows account only (no admin needed) and adds Start menu and desktop shortcuts. Nothing else is installed: no drivers or background services."
	if installed {
		q = "F108 Studio " + prev + " is installed. Update it to " + version + "?\n\nYour settings and saved setups are kept."
	}
	if say(q, winutil.YesNo|winutil.IconAsk) != winutil.IDYes {
		return
	}

	if !edgeInstalled() {
		if say("F108 Studio shows its window with Microsoft Edge, which normally comes with Windows, but it wasn't found.\n\nOpen Microsoft's Edge download page now? Setup will still finish installing.", winutil.YesNo|winutil.IconWarn) == winutil.IDYes {
			openPage(edgeDLPage)
		}
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		say("Couldn't create the app folder:\n"+err.Error(), winutil.IconError)
		return
	}
	exe := filepath.Join(dir, "F108Studio.exe")
	if err := writeFile(exe, appExe); err != nil {
		say("Setup stopped. Nothing was changed.", winutil.IconInfo)
		return
	}
	uninst := filepath.Join(dir, "Uninstall.exe")
	if err := copySelf(uninst); err != nil {
		say("Couldn't add the uninstaller:\n"+err.Error(), winutil.IconError)
		return
	}

	var warn []string
	if p, err := winutil.ProgramsDir(); err == nil {
		if winutil.Shortcut(filepath.Join(p, appName+".lnk"), exe, "", dir, "Lighting, keys and screen for the Aula F108 Pro") != nil {
			warn = append(warn, "Start menu shortcut")
		}
	}
	if d, err := winutil.DesktopDir(); err == nil {
		if winutil.Shortcut(filepath.Join(d, appName+".lnk"), exe, "", dir, "Lighting, keys and screen for the Aula F108 Pro") != nil {
			warn = append(warn, "desktop shortcut")
		}
	}

	// Settings > Apps entry, so it uninstalls the normal way.
	set := func(n, v string) { winutil.SetString(uninstKey, n, v) }
	set("DisplayName", appName)
	set("DisplayVersion", version)
	set("Publisher", publisher)
	set("DisplayIcon", exe)
	set("InstallLocation", dir)
	set("UninstallString", `"`+uninst+`" /uninstall`)
	set("QuietUninstallString", `"`+uninst+`" /uninstall`)
	set("URLInfoAbout", "https://github.com/utotoy/F108-pro-software")
	winutil.SetDWORD(uninstKey, "NoModify", 1)
	winutil.SetDWORD(uninstKey, "NoRepair", 1)
	winutil.SetDWORD(uninstKey, "EstimatedSize", uint32((len(appExe)*2)/1024))

	// If sign-in clock sync was switched on, keep it pointing at the installed copy.
	if v, ok := winutil.GetString(runKey, appName); ok && strings.Contains(v, "--sync-clock") {
		winutil.SetString(runKey, appName, `"`+exe+`" --sync-clock`)
	}

	done := "F108 Studio is installed."
	if len(warn) > 0 {
		done += "\n\n(Couldn't add the " + strings.Join(warn, " and ") + ". You can open the app from " + dir + ".)"
	}
	if say(done+"\n\nOpen it now?", winutil.YesNo|winutil.IconInfo) == winutil.IDYes {
		exec.Command(exe).Start()
	}
}

func uninstall() {
	dir, err := installDir()
	if err != nil {
		say(err.Error(), winutil.IconError)
		return
	}
	if say("Remove F108 Studio from this PC?\n\nYour keyboard keeps its current lighting and keys.", winutil.YesNo|winutil.IconAsk|winutil.DefButton2) != winutil.IDYes {
		return
	}
	exe := filepath.Join(dir, "F108Studio.exe")
	for {
		err := os.Remove(exe)
		if err == nil || errors.Is(err, os.ErrNotExist) {
			break
		}
		if say("F108 Studio seems to be open.\n\nClose its window, then click Retry.", winutil.RetryCancel|winutil.IconWarn) != winutil.IDRetry {
			say("Nothing was removed.", winutil.IconInfo)
			return
		}
	}
	if p, err := winutil.ProgramsDir(); err == nil {
		os.Remove(filepath.Join(p, appName+".lnk"))
	}
	if d, err := winutil.DesktopDir(); err == nil {
		os.Remove(filepath.Join(d, appName+".lnk"))
	}
	if v, ok := winutil.GetString(runKey, appName); ok && strings.Contains(strings.ToLower(v), strings.ToLower(dir)) {
		winutil.DeleteValue(runKey, appName)
	}
	winutil.DeleteKey(uninstKey)

	if data := filepath.Join(os.Getenv("LOCALAPPDATA"), "F108Studio"); filepath.IsAbs(data) {
		if _, err := os.Stat(data); err == nil &&
			say("Also delete your F108 Studio settings and saved setups?\n\nChoose No to keep them for a future reinstall.", winutil.YesNo|winutil.IconAsk|winutil.DefButton2) == winutil.IDYes {
			os.RemoveAll(data)
		}
	}

	// The uninstaller can't delete itself while running: a hidden command
	// removes the folder a moment after this exits. The path is checked so
	// only F108 Studio's own folder can ever be removed.
	if safeToRemove(dir) {
		cmd := exec.Command("cmd.exe")
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000,
			CmdLine: `/d /c ping -n 3 127.0.0.1 >nul & rmdir /s /q "` + dir + `"`}
		cmd.Start()
	}
	say("F108 Studio was removed.", winutil.IconInfo)
	time.Sleep(200 * time.Millisecond)
}

// safeToRemove only allows ...\Programs\F108 Studio, with nothing in the path
// that the command line could misread.
func safeToRemove(dir string) bool {
	clean := filepath.Clean(dir)
	return filepath.IsAbs(clean) &&
		strings.EqualFold(filepath.Base(clean), appName) &&
		strings.EqualFold(filepath.Base(filepath.Dir(clean)), "Programs") &&
		!strings.ContainsAny(clean, "\"%^&|<>!\r\n")
}

func main() {
	winutil.HardenDLLSearch()
	for _, a := range os.Args[1:] {
		if strings.EqualFold(a, "/uninstall") || strings.EqualFold(a, "--uninstall") {
			uninstall()
			return
		}
	}
	install()
}
