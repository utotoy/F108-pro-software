// Added for F108 Studio, by czy. Vibe coded with Claude (AI).
// Read-only device scan: lists HID interfaces with their IDs, names and
// report sizes. Devices are opened with no read/write access, so nothing is
// ever sent to them, and keyboards the system holds exclusively still show up.

package aula

import (
	"syscall"
	"unsafe"
)

// HIDInfo describes one HID interface (top-level collection) of a device.
type HIDInfo struct {
	VID, PID, Release      uint16
	UsagePage, Usage       uint16
	InLen, OutLen, FeatLen uint16
	Product, Manufacturer  string
}

var (
	procHidD_GetProductString      = modHID.NewProc("HidD_GetProductString")
	procHidD_GetManufacturerString = modHID.NewProc("HidD_GetManufacturerString")
)

func hidString(proc *syscall.LazyProc, h syscall.Handle) string {
	var buf [127]uint16
	r, _, _ := proc.Call(uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)*2))
	if r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:])
}

// Scan lists every HID interface currently plugged in.
func Scan() []HIDInfo {
	var out []HIDInfo
	var hidGUID guid
	procHidD_GetHidGuid.Call(uintptr(unsafe.Pointer(&hidGUID)))
	devInfo, _, _ := procSetupDiGetClassDevsW.Call(uintptr(unsafe.Pointer(&hidGUID)), 0, 0, digcfPresent|digcfDeviceInterface)
	if syscall.Handle(devInfo) == invalidHandleValue {
		return nil
	}
	defer procSetupDiDestroyDeviceInfoList.Call(devInfo)

	var iface spDeviceInterfaceData
	iface.CbSize = uint32(unsafe.Sizeof(iface))
	for i := uint32(0); i < 1024; i++ {
		r, _, _ := procSetupDiEnumDeviceInterfaces.Call(devInfo, 0, uintptr(unsafe.Pointer(&hidGUID)), uintptr(i), uintptr(unsafe.Pointer(&iface)))
		if r == 0 {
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
		// Access 0: query-only. Works for keyboards and mice too, and cannot write.
		hr, _, _ := procCreateFileW.Call(uintptr(unsafe.Pointer(p)), 0, fileShareRead|fileShareWrite, 0, openExisting, 0, 0)
		h := syscall.Handle(hr)
		if h == invalidHandleValue {
			continue
		}
		var attrs hidAttributes
		attrs.Size = uint32(unsafe.Sizeof(attrs))
		if r, _, _ := procHidD_GetAttributes.Call(uintptr(h), uintptr(unsafe.Pointer(&attrs))); r == 0 {
			procCloseHandle.Call(uintptr(h))
			continue
		}
		info := HIDInfo{VID: attrs.VendorID, PID: attrs.ProductID, Release: attrs.VersionNumber,
			Product: hidString(procHidD_GetProductString, h), Manufacturer: hidString(procHidD_GetManufacturerString, h)}
		var pre uintptr
		if r, _, _ := procHidD_GetPreparsedData.Call(uintptr(h), uintptr(unsafe.Pointer(&pre))); r != 0 {
			var caps hidpCaps
			procHidP_GetCaps.Call(pre, uintptr(unsafe.Pointer(&caps)))
			procHidD_FreePreparsedData.Call(pre)
			info.UsagePage, info.Usage = caps.UsagePage, caps.Usage
			info.InLen, info.OutLen, info.FeatLen = caps.InputReportByteLength, caps.OutputReportByteLength, caps.FeatureReportByteLength
		}
		procCloseHandle.Call(uintptr(h))
		out = append(out, info)
	}
	return out
}
