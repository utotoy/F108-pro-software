# Package aula

The keyboard protocol code in this folder comes from
[parsiya/f108-pro](https://github.com/parsiya/f108-pro) (`pkg/aula`, commit
`f7782b0`), used under the MIT License in [LICENSE](LICENSE).

Changes made for F108 Studio:

* Only the Windows transport is included (`transport_windows.go`); the Linux
  transport and the hardware tests were left out.
* Added `present_windows.go` (`Present`, `ScreenPresent`) so the app can see
  when the keyboard is plugged in or unplugged.

The protocol files themselves are unchanged.
