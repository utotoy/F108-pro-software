# F108 Studio

A small, friendly Windows app for the **Aula F108 Pro** keyboard: lighting
effects, per-key colours, key remapping, the little screen and its clock.
One `.exe`, no installer, about 7 MB.

Made by **czy**. Vibe coded: built by describing what it should do to an AI
assistant (Claude), then testing and refining it together.

> Unofficial. Not made by or affiliated with Aula. Use at your own risk.

![Lighting section](docs/screenshot-lighting.png)

## Features

- **Lighting:** all 20 built-in effects with colour, brightness, speed and direction. Changes apply as you click, with undo.
- **Paint keys:** click or drag to colour single keys, plus an eraser, a colour picker (Alt+click), recent colours and ready-made looks.
- **Remap keys:** press the key or shortcut you want (for example Ctrl+C), or pick a media or mouse action, on the normal or Fn layer.
- **Screen:** put a picture or GIF on the 240×135 screen. It has a frame-by-frame player and a memory gauge, and it fits GIFs with too many frames.
- **Time sync:** set the screen clock now, whenever the keyboard connects, and every hour.
- **Saved setups:** switch between named setups in one click, and back them up to a file.
- **Appearance:** seven themes, any accent colour (contrast is checked), three text sizes and reduced motion.
- **Exact colours:** a shade square, a hue slider, R/G/B values (0–255) and hex codes, with saved colours.
- **Reset to defaults:** clears every remap and restores the factory lighting and clock, using only the mouse.

## Requirements

- Windows 10 or 11, 64-bit, with Microsoft Edge (built into Windows)
- The keyboard connected by **USB cable**. Wireless and Bluetooth are not supported.
- The Aula app closed while F108 Studio runs

## Download and run

Grab `F108Studio.exe` from the Releases page and double-click it. The exe isn't
code-signed, so Windows SmartScreen will warn on first run: choose
**More info → Run anyway**, or right-click the file, open **Properties** and
tick **Unblock**.

## Build from source

Install [Go 1.24 or newer](https://go.dev/dl/). The app has no third-party
dependencies.

```powershell
# Windows
.\build.ps1
```

```sh
# Linux or macOS (cross-compiles the Windows exe)
./build.sh
```

The app icon is embedded through `rsrc_windows_amd64.syso`, which Go links in
automatically. To redraw it, run `python tools/make_icon.py` (needs Pillow).

## How it works

```
F108Studio.exe
 ├─ aula/      USB HID protocol for the F108 Pro (feature reports on interface 3,
 │             screen data on interface 2), from parsiya/f108-pro
 ├─ main.go    local engine: validates every request, talks to the keyboard,
 │             and opens the window
 └─ ui.html    the interface, embedded in the exe and shown in a chromeless
               Microsoft Edge app window with its own private profile
```

The engine listens only on `127.0.0.1`. The window reaches it with a random
token that is new on every run. The app quits when you close its window.

The keyboard can't report its settings back, so the app keeps your settings in
its own window profile under `%LOCALAPPDATA%\F108Studio`.

## Safety

- The app never touches the keyboard's firmware.
- Every command is checked against values the keyboard is known to accept: effect 0–19, brightness and speed 0–5, real key indexes only, and only the tested remap types. Anything else is refused.
- The Fn key can never be remapped, so the keyboard's own Fn shortcuts keep working.
- Screen uploads are capped at **141 frames**. The screen's flash slot holds no more, and uploading more permanently corrupted the menu graphics on [one owner's keyboard](https://parsiya.net/blog/ai-borked-keyboard/). The engine also checks each upload's size, frame count and frame timings.
- The keyboard always gets a short pause between writes, and the app won't quit halfway through a write or screen upload.

## Security

- The engine listens on loopback only and uses a 128-bit token for each run, compared in constant time.
- It checks the Host header (against DNS rebinding) and the Origin and Sec-Fetch-Site headers, so websites can't drive the keyboard.
- JSON requests are strict: unknown fields are rejected and bodies have size limits. The server has timeouts.
- The page's Content-Security-Policy only lets the app's own embedded script run (pinned by its SHA-256 hash), and blocks framing.
- If the usual port is taken, the app checks that the program there really is F108 Studio before reusing it. Otherwise it switches to a random private port.
- It uses only the Go standard library, so there are no third-party packages to trust.

## Limitations

- **Light bar and side lights:** these only change with Fn key combos on the keyboard itself.
- **Key response time, sleep time and the Fn switch:** the Aula app has these, but their command format isn't documented yet.
- **Macros:** the protocol is documented upstream but untested, so they're left out.
- **Music sync:** the keyboard has no built-in music mode, and per-key updates take about a second.

## Credits

The keyboard protocol was reverse-engineered by Parsia in
[parsiya/f108-pro](https://github.com/parsiya/f108-pro). The `aula/` folder is
used under its MIT License; see [aula/README.md](aula/README.md).

## License

MIT © 2026 czy. See [LICENSE](LICENSE). The `aula/` folder keeps its own MIT License.
