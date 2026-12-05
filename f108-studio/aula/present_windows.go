// Added for F108 Studio, by czy. Vibe coded with Claude (AI).
// Everything else in this folder is from parsiya/f108-pro (see README.md).

package aula

// Present reports whether the keyboard's configuration interface is plugged in.
func Present() bool {
	_, err := findHIDDevice(VendorID, ProductID, 0xFF13)
	return err == nil
}

// ScreenPresent reports whether the LCD data interface is visible.
func ScreenPresent() bool {
	_, err := findHIDDevice(VendorID, ProductID, 0xFF68)
	return err == nil
}
