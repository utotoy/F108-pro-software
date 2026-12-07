// F108 Studio, by czy. Vibe coded with Claude (AI).

// Keyboard detection. F108 Studio recognises Aula keyboards and says what it
// can do for each one, but it only ever sends commands to models listed here
// with support "full". Everything else is read-only: detected, named, and
// offered a VIA link or a device report so support can be added safely.

package main

import (
	"fmt"
	"sort"
	"strings"

	"f108studio/aula"
)

// Support levels, from most to least.
const (
	supportFull  = "full"  // F108 Studio controls it
	supportCable = "cable" // supported keyboard on wireless: lighting only (experimental)
	supportVIA   = "via"   // has VIA firmware: use the VIA configurator
	supportNone  = "none"  // recognised as Aula, not supported yet
)

type model struct {
	Name    string
	VID     uint16
	PID     uint16
	Support string
	Match   string // optional: product string must contain this (case-insensitive)
}

// knownModels lists keyboards identified by USB ID. To add full support for a
// new model, its protocol must be documented and tested on real hardware first.
var knownModels = []model{
	{Name: "AULA F108 Pro", VID: 0x0C45, PID: 0x800A, Support: supportFull},
	{Name: "AULA F108 Pro wireless receiver", VID: 0x05AC, PID: 0x024F, Support: supportCable, Match: "F108"},
}

// Found is one detected keyboard, as the app window sees it.
type Found struct {
	Name    string `json:"name"`
	ID      string `json:"id"`
	Support string `json:"support"`
	Report  string `json:"report"`
}

func isAulaName(s string) bool { return strings.Contains(strings.ToUpper(s), "AULA") }

func hasVIA(ifs []aula.HIDInfo) bool {
	for _, f := range ifs {
		if f.UsagePage == 0xFF60 && f.Usage == 0x61 { // VIA / QMK raw HID interface
			return true
		}
	}
	return false
}

func isKeyboard(ifs []aula.HIDInfo) bool {
	for _, f := range ifs {
		if f.UsagePage == 0x01 && f.Usage == 0x06 {
			return true
		}
	}
	return false
}

func describe(ifs []aula.HIDInfo) (name string) {
	for _, f := range ifs {
		if strings.TrimSpace(f.Product) != "" {
			return strings.TrimSpace(f.Product)
		}
	}
	return "Unnamed device"
}

// report is a plain-text summary for adding support. No serial numbers.
func report(name string, vid, pid uint16, ifs []aula.HIDInfo) string {
	var b strings.Builder
	fmt.Fprintf(&b, "F108 Studio device report\nDevice: %s\nUSB ID: %04X:%04X\n", name, vid, pid)
	if len(ifs) > 0 {
		fmt.Fprintf(&b, "Manufacturer: %s\nRelease: %04X\n", ifs[0].Manufacturer, ifs[0].Release)
	}
	b.WriteString("Interfaces (usage page:usage, input/output/feature report bytes):\n")
	for _, f := range ifs {
		fmt.Fprintf(&b, "  %04X:%04X  in %d  out %d  feature %d\n", f.UsagePage, f.Usage, f.InLen, f.OutLen, f.FeatLen)
	}
	return b.String()
}

// detect groups HID interfaces by device and classifies the Aula ones.
// With all=true it also returns every other keyboard, for "Don't see yours?".
func detect(all bool) (aulas []Found, others []Found, fullPresent, screenPresent bool) {
	groups := map[[2]uint16][]aula.HIDInfo{}
	for _, f := range aula.Scan() {
		k := [2]uint16{f.VID, f.PID}
		groups[k] = append(groups[k], f)
		if f.VID == 0x0C45 && f.PID == 0x800A {
			if f.UsagePage == 0xFF13 {
				fullPresent = true
			}
			if f.UsagePage == 0xFF68 {
				screenPresent = true
			}
		}
	}
	for k, ifs := range groups {
		name := describe(ifs)
		support := ""
		for _, m := range knownModels {
			if m.VID == k[0] && m.PID == k[1] && (m.Match == "" || strings.Contains(strings.ToUpper(name), strings.ToUpper(m.Match))) {
				support, name = m.Support, m.Name
				break
			}
		}
		aulaNamed := isAulaName(name) || isAulaName(ifs[0].Manufacturer)
		if support == "" && aulaNamed {
			support = supportNone
			if hasVIA(ifs) {
				support = supportVIA
			}
			if !strings.Contains(strings.ToUpper(name), "AULA") {
				name = "AULA " + name
			}
		}
		f := Found{Name: name, ID: fmt.Sprintf("%04X:%04X", k[0], k[1]), Support: support, Report: report(name, k[0], k[1], ifs)}
		switch {
		case support != "":
			aulas = append(aulas, f)
		case all && isKeyboard(ifs):
			f.Support = supportNone
			if hasVIA(ifs) {
				f.Support = supportVIA
			}
			others = append(others, f)
		}
	}
	rank := map[string]int{supportFull: 0, supportCable: 1, supportVIA: 2, supportNone: 3}
	sort.Slice(aulas, func(i, j int) bool { return rank[aulas[i].Support] < rank[aulas[j].Support] })
	sort.Slice(others, func(i, j int) bool { return others[i].Name < others[j].Name })
	return
}
