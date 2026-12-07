// Added for F108 Studio, by czy. Vibe coded with Claude (AI).
// Experimental 2.4 GHz lighting, lighting effects only. The packet layout comes
// from the f108-pro protocol notes (command 05 10, decompiled from the Aula
// software) and is marked unverified there. Only a single all-in-one lighting
// packet is ever sent; nothing that touches remaps, the screen or firmware.

package aula

import (
	"errors"
	"strings"
	"syscall"
	"unsafe"
)

const (
	dongleVID = 0x05AC
	donglePID = 0x024F
)

// WirelessPresent reports whether the F108 Pro's own receiver is plugged in
// with the exact vendor interface the wireless packet needs.
func WirelessPresent() bool { _, err := findWireless(); return err == nil }

func findWireless() (string, error) {
	// Same enumeration as Scan, but returns the device path of the one interface
	// that matches every check: receiver IDs, "F108" in its name, a vendor
	// usage page and a 64-byte (+ report ID) feature report.
	var hidGUID guid
	procHidD_GetHidGuid.Call(uintptr(unsafe.Pointer(&hidGUID)))
	devInfo, _, _ := procSetupDiGetClassDevsW.Call(uintptr(unsafe.Pointer(&hidGUID)), 0, 0, digcfPresent|digcfDeviceInterface)
	if syscall.Handle(devInfo) == invalidHandleValue {
		return "", errors.New("no receiver")
	}
	defer procSetupDiDestroyDeviceInfoList.Call(devInfo)
	var iface spDeviceInterfaceData
	iface.CbSize = uint32(unsafe.Sizeof(iface))
	for i := uint32(0); i < 1024; i++ {
		if r, _, _ := procSetupDiEnumDeviceInterfaces.Call(devInfo, 0, uintptr(unsafe.Pointer(&hidGUID)), uintptr(i), uintptr(unsafe.Pointer(&iface))); r == 0 {
			break
		}
		path, err := getDeviceInterfaceDetail(devInfo, &iface)
		if err != nil {
			continue
		}
		p, err := syscall.UTF16PtrFromString(path)
		if err != nil {
			continue
		}
		hr, _, _ := procCreateFileW.Call(uintptr(unsafe.Pointer(p)), 0, fileShareRead|fileShareWrite, 0, openExisting, 0, 0)
		h := syscall.Handle(hr)
		if h == invalidHandleValue {
			continue
		}
		var attrs hidAttributes
		attrs.Size = uint32(unsafe.Sizeof(attrs))
		ok := false
		if r, _, _ := procHidD_GetAttributes.Call(uintptr(h), uintptr(unsafe.Pointer(&attrs))); r != 0 &&
			attrs.VendorID == dongleVID && attrs.ProductID == donglePID &&
			strings.Contains(strings.ToUpper(hidString(procHidD_GetProductString, h)), "F108") {
			var pre uintptr
			if r, _, _ := procHidD_GetPreparsedData.Call(uintptr(h), uintptr(unsafe.Pointer(&pre))); r != 0 {
				var caps hidpCaps
				procHidP_GetCaps.Call(pre, uintptr(unsafe.Pointer(&caps)))
				procHidD_FreePreparsedData.Call(pre)
				ok = caps.UsagePage >= 0xFF00 && caps.FeatureReportByteLength == reportSize+1
			}
		}
		procCloseHandle.Call(uintptr(h))
		if ok {
			return path, nil
		}
	}
	return "", errors.New("the F108 Pro receiver wasn't found")
}

// SetLightingWireless sends one lighting packet through the receiver.
// The caller must validate cfg first (the app does, with the same limits as wired).
func SetLightingWireless(cfg LightingConfig) error {
	if cfg.Mode > 19 || cfg.Brightness > 5 || cfg.Speed > 5 || cfg.Direction > 1 {
		return errors.New("refused: value out of range")
	}
	path, err := findWireless()
	if err != nil {
		return err
	}
	h, err := openHIDHandle(path)
	if err != nil {
		return errors.New("the receiver is busy. Close the Aula app and try again")
	}
	defer procCloseHandle.Call(uintptr(h))

	var buf [reportSize + 1]byte // buf[0] = report ID 0
	p := buf[1:]
	p[0], p[1] = 0x05, 0x10
	p[3] = byte(cfg.Mode)
	if cfg.Mode != ModeOff {
		p[4], p[5], p[6] = cfg.R, cfg.G, cfg.B
		if cfg.Colorful {
			p[11] = 1
		}
		p[12], p[13], p[14] = cfg.Brightness, cfg.Speed, cfg.Direction
	}
	p[17], p[18] = 0x55, 0xAA
	if r, _, e := procHidD_SetFeature.Call(uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf))); r == 0 {
		return errors.New("the receiver didn't take that: " + e.Error())
	}
	return nil
}
