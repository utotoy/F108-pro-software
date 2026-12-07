# F108 Studio, by czy. Vibe coded with Claude (AI).
"""Draw the F108 Studio icon and embed it in a Windows resource object.

Writes rsrc_windows_amd64.syso (the app: icon only) and
installer/rsrc_windows_amd64.syso (Setup: icon plus a manifest saying it runs
without admin rights and is DPI aware). `go build` links them in automatically.
Also writes ../docs/icon.png as a preview.

Needs Pillow:  pip install pillow
Run from anywhere:  python tools/make_icon.py
"""
import io
import os
import struct

from PIL import Image, ImageDraw

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(HERE)
SIZES = [16, 24, 32, 48, 64, 128, 256]


def draw(size):
    """A tiny graphite keyboard with four coloured keys and a space bar."""
    s = size * 4  # draw large, then scale down for clean edges
    im = Image.new("RGBA", (s, s), (0, 0, 0, 0))
    d = ImageDraw.Draw(im)

    def box(x0, y0, x1, y1, radius, fill):
        d.rounded_rectangle([x0 * s / 64, y0 * s / 64, x1 * s / 64, y1 * s / 64], radius=radius * s / 64, fill=fill)

    box(3, 14, 61, 50, 9, (27, 28, 31, 255))
    for x, colour in [(10, (255, 90, 54)), (21, (255, 214, 10)), (32, (52, 199, 89)), (43, (10, 132, 255))]:
        box(x, 21, x + 9, 30, 2.5, colour + (255,))
    box(10, 34, 54, 43, 2.5, (232, 233, 235, 255))
    return im.resize((size, size), Image.LANCZOS)


MANIFEST = b"""<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <assemblyIdentity type="win32" name="czy.F108Studio.Setup" version="1.1.0.0" processorArchitecture="amd64"/>
  <description>F108 Studio Setup</description>
  <trustInfo xmlns="urn:schemas-microsoft-com:asm.v3"><security><requestedPrivileges>
    <requestedExecutionLevel level="asInvoker" uiAccess="false"/>
  </requestedPrivileges></security></trustInfo>
  <compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1"><application>
    <supportedOS Id="{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}"/>
  </application></compatibility>
  <application xmlns="urn:schemas-microsoft-com:asm.v3"><windowsSettings>
    <dpiAware xmlns="http://schemas.microsoft.com/SMI/2005/WindowsSettings">true/pm</dpiAware>
    <dpiAwareness xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">PerMonitorV2</dpiAwareness>
  </windowsSettings></application>
  <dependency><dependentAssembly>
    <assemblyIdentity type="win32" name="Microsoft.Windows.Common-Controls" version="6.0.0.0" processorArchitecture="*" publicKeyToken="6595b64144ccf1df" language="*"/>
  </dependentAssembly></dependency>
</assembly>
"""


def resource_object(images, manifest=None):
    """Build a COFF object holding RT_ICON entries, one RT_GROUP_ICON and an optional RT_MANIFEST."""
    group = struct.pack("<HHH", 0, 1, len(images))
    for i, (size, data) in enumerate(images):
        group += struct.pack("<BBBBHHIH", size % 256, size % 256, 0, 0, 1, 32, len(data), i + 1)

    types = {3: [(i + 1, data) for i, (_, data) in enumerate(images)], 14: [(1, group)]}
    if manifest:
        types[24] = [(1, manifest)]
    order = sorted(types)

    def directory(entries):
        return struct.pack("<IIHHHH", 0, 0, 0, 0, 0, entries)

    # Lay out: root dir, one dir per type, one name dir per entry, data entries, data.
    offset = 16 + 8 * len(order)
    type_at = {}
    for t in order:
        type_at[t] = offset
        offset += 16 + 8 * len(types[t])
    name_at, entry_at, data_at = {}, {}, {}
    for t in order:
        for i, _ in types[t]:
            name_at[(t, i)] = offset
            offset += 24
    for t in order:
        for i, _ in types[t]:
            entry_at[(t, i)] = offset
            offset += 16
    for t in order:
        for i, data in types[t]:
            offset = (offset + 7) & ~7
            data_at[(t, i)] = offset
            offset += len(data)

    sec = bytearray(offset)
    relocations = []
    sec[0:16] = directory(len(order))
    for k, t in enumerate(order):
        sec[16 + 8 * k:24 + 8 * k] = struct.pack("<II", t, 0x80000000 | type_at[t])
    for t in order:
        o = type_at[t]
        sec[o:o + 16] = directory(len(types[t]))
        for k, (i, _) in enumerate(types[t]):
            sec[o + 16 + 8 * k:o + 24 + 8 * k] = struct.pack("<II", i, 0x80000000 | name_at[(t, i)])
        for i, data in types[t]:
            o = name_at[(t, i)]
            sec[o:o + 16] = directory(1)
            sec[o + 16:o + 24] = struct.pack("<II", 0x409, entry_at[(t, i)])  # English (US)
            o = entry_at[(t, i)]
            sec[o:o + 16] = struct.pack("<IIII", data_at[(t, i)], len(data), 0, 0)
            relocations.append(o)  # the data address is fixed up by the linker
            d = data_at[(t, i)]
            sec[d:d + len(data)] = data

    raw_at = 20 + 40
    reloc_at = raw_at + len(sec)
    symbols_at = reloc_at + 10 * len(relocations)
    header = struct.pack("<HHIIIHH", 0x8664, 1, 0, symbols_at, 1, 0, 0)  # x86-64, one section
    section = struct.pack("<8sIIIIIIHHI", b".rsrc\0\0\0", 0, 0, len(sec), raw_at, reloc_at, 0,
                          len(relocations), 0, 0x40000040)
    relocs = b"".join(struct.pack("<IIH", r, 0, 3) for r in relocations)  # IMAGE_REL_AMD64_ADDR32NB
    symbol = struct.pack("<8sIhHBB", b".rsrc\0\0\0", 0, 1, 0, 3, 0)
    strings = struct.pack("<I", 4)
    return header + section + bytes(sec) + relocs + symbol + strings


def main():
    images = []
    for size in SIZES:
        buf = io.BytesIO()
        draw(size).save(buf, "PNG")
        images.append((size, buf.getvalue()))
    os.makedirs(os.path.join(ROOT, "docs"), exist_ok=True)
    draw(256).save(os.path.join(ROOT, "docs", "icon.png"))
    with open(os.path.join(ROOT, "rsrc_windows_amd64.syso"), "wb") as f:
        f.write(resource_object(images))
    os.makedirs(os.path.join(ROOT, "installer"), exist_ok=True)
    with open(os.path.join(ROOT, "installer", "rsrc_windows_amd64.syso"), "wb") as f:
        f.write(resource_object(images, MANIFEST))
    print("Wrote rsrc_windows_amd64.syso, installer/rsrc_windows_amd64.syso and docs/icon.png")


if __name__ == "__main__":
    main()
