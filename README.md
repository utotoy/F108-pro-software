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
- **Paint keys:** colour single keys by clicking or dragging. There's an eraser, a colour picker (Alt+click), recent colours and ready-made looks.
- **Remap keys:** press the key or shortcut you want, or pick a media or mouse action, on the normal or Fn layer. There are one-click popular changes and a **swap two keys** helper. Before sending, it warns you if a key could no longer be typed.
- **Key tester:** press keys to see each one light up, showing what it really types, remaps included.
- **Screen:** put a picture or GIF on the 240×135 screen, or make one from your own text. It has a frame-by-frame player, a frame counter and a memory gauge, and it fits GIFs with too many frames.
- **Time sync:** set the screen clock now, whenever the keyboard connects, every hour, or at Windows sign-in even with the app closed.
- **Every Aula keyboard is recognised:** the F108 Pro gets full controls, VIA-capable Aula boards get a button to open VIA, and other models are named and never sent anything. A one-click device report helps add support safely.
- **Wireless (experimental):** lighting effects through the F108 Pro's 2.4 GHz receiver, off until you turn it on.
- **Saved setups:** switch between named setups in one click, and back them up to a file.
- **Easy to find:** press **Ctrl+K** to search any setting by name.
- **Appearance:** seven themes, any accent colour (contrast is checked), three text sizes and reduced motion.
- **Fits any screen:** the window sizes itself to your display and reconnects by itself after unplugging.
- **Reset to defaults:** clears every remap and restores the factory lighting and clock, using only the mouse.

## Requirements

- Windows 10 or 11, 64-bit, with Microsoft Edge (built into Windows)
- The keyboard connected by **USB cable**. Wireless and Bluetooth are not supported.
- The Aula app closed while F108 Studio runs

## Download

Two versions are on the Releases page, with the same app inside:

- **F108Studio-Setup.exe** (installer): installs for your Windows account only, so no admin is needed. It adds Start menu and desktop shortcuts and an entry in **Settings → Apps** for uninstalling. The only thing the app needs is Microsoft Edge, which comes with Windows; if it's missing, Setup offers Microsoft's download page.
- **F108Studio.exe** (portable): just double-click it, no install.

Neither is code-signed yet, so Windows SmartScreen will warn on first run: choose
**More info → Run anyway**.

## Build from source

Install [Go 1.24 or newer](https://go.dev/dl/). The app has no third-party
dependencies.

```powershell
# Windows: builds dist\F108Studio.exe and dist\F108Studio-Setup.exe
.\build.ps1
```

```sh
# Linux or macOS (cross-compiles both Windows exes)
./build.sh
```

The app icon is embedded through `rsrc_windows_amd64.syso`, which Go links in
automatically. To redraw it, run `python tools/make_icon.py` (needs Pillow).

## How it works

```
F108Studio.exe
 ├─ aula/        USB HID protocol for the F108 Pro, from parsiya/f108-pro,
 │               plus a read-only device scan and experimental wireless lighting
 ├─ models.go    which keyboards are recognised, and what each may receive
 ├─ main.go      local engine: checks every request, talks to the keyboard,
 │               opens the window
 ├─ winutil/     Windows helpers: safe DLL loading, registry, shortcuts
 ├─ ui.html      the interface, embedded in the exe and shown in a chromeless
 │               Microsoft Edge app window with its own private profile
 └─ installer/   F108Studio-Setup.exe, which embeds the app
```

The engine listens only on `127.0.0.1`. The window reaches it with a random
token that is new on every run. The app quits only when its window is really
closed, so minimising it never breaks the connection.

## Safety

- The app never touches the keyboard's firmware.
- Before every write, it checks the keyboard's identity: the right USB IDs, interfaces and report sizes. A different board or firmware gets nothing.
- Only the F108 Pro is ever written to. Other Aula keyboards are detected read-only.
- Every value is checked against a list of known-good values: effect 0–19, brightness and speed 0–5, real key indexes only, and only the tested remap types. Anything else is refused.
- The Fn key can never be remapped, so the keyboard's own Fn shortcuts keep working.
- Screen uploads are capped at **141 frames**. The screen's flash slot holds no more, and uploading more permanently corrupted the menu graphics on [one owner's keyboard](https://parsiya.net/blog/ai-borked-keyboard/). The engine also checks each upload's size, frame count and timings, and that the keyboard is plugged in before it starts.
- A write budget allows short bursts, then slows down, to spare the keyboard's memory. At most 4 writes can be waiting at once.
- The app won't quit halfway through a write or a screen upload, and it warns you if you try to close the window during one.
- Wireless is lighting effects only, off until you turn it on, with the same checks as the cable.

## Security

- The engine listens on loopback only and uses a 128-bit token for each run, compared in constant time.
- It checks the Host header (against DNS rebinding) and the Origin and Sec-Fetch-Site headers, so websites can't drive the keyboard.
- JSON requests are strict: unknown fields are rejected and bodies have size limits. The server has timeouts.
- The page's Content-Security-Policy only lets the app's own embedded script run (pinned by its SHA-256 hash), and blocks framing.
- If the usual port is taken, the app checks that the program there really is F108 Studio before reusing it. Otherwise it switches to a random private port.
- It loads system DLLs only from System32, so a fake DLL dropped next to the exe (for example in Downloads) is never loaded.
- Requests are only accepted with the exact content type the app sends, and the window can open only a fixed list of web pages.
- Device names read from USB hardware are always shown as plain text, never run as code.
- The installer writes only to your user folders and HKEY_CURRENT_USER. The uninstaller can only ever delete F108 Studio's own folder.
- It uses only the Go standard library, so there are no third-party packages to trust.
- Memory was checked with soak tests: thousands of requests and repeated 214-frame GIF loads, with no growth in either the window or the engine.

## Limitations

- **Key response time ("sensitivity"), sleep time and the Fn switch:** the Aula app has these, but their command format isn't documented, and guessing could store wrong values. They can be added after recording the real command from the Aula app with a USB capture.
- **Macros:** the protocol is documented upstream but has never been tried on a keyboard, so it's left out.
- **Light bar and side lights:** these only change with Fn key combos on the keyboard itself.
- **Firmware updates:** deliberately left out. That's the main way keyboards get bricked.
- **Other Aula models:** they're recognised but not controlled until their protocol is known and tested.

## Credits

The keyboard protocol was reverse-engineered by Parsia in
[parsiya/f108-pro](https://github.com/parsiya/f108-pro). The `aula/` folder is
used under its MIT License; see [aula/README.md](aula/README.md).

## License

MIT © 2026 czy. See [LICENSE](LICENSE). The `aula/` folder keeps its own MIT License.
