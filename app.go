package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

var lsregister = "/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister"

func appPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Applications", "Khinetic.app")
}

const desktopBundleID = "dev.khinetic.desktop"

var desktopAppDirs = []string{"/Applications"}

func isDesktopBundle(root string) bool {
	b, err := os.ReadFile(filepath.Join(root, "Contents", "Info.plist"))
	return err == nil && bytes.Contains(b, []byte("<string>"+desktopBundleID+"</string>"))
}

func desktopAppInstalled() bool {
	home, _ := os.UserHomeDir()
	for _, d := range append(desktopAppDirs, filepath.Join(home, "Applications")) {
		if isDesktopBundle(filepath.Join(d, "Khinetic.app")) {
			return true
		}
	}
	return false
}

func appInfoPlist() string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key>
  <string>Khinetic</string>
  <key>CFBundleDisplayName</key>
  <string>Khinetic</string>
  <key>CFBundleIdentifier</key>
  <string>dev.khinetic.app</string>
  <key>CFBundleExecutable</key>
  <string>Khinetic</string>
  <key>CFBundleIconFile</key>
  <string>AppIcon</string>
  <key>CFBundlePackageType</key>
  <string>APPL</string>
  <key>CFBundleShortVersionString</key>
  <string>` + xmlText(strings.TrimPrefix(version, "v")) + `</string>
  <key>LSMinimumSystemVersion</key>
  <string>11.0</string>
  <key>LSUIElement</key>
  <true/>
</dict>
</plist>
`
}

func appLauncher(url string) string {
	return "#!/bin/sh\nlaunchctl kickstart gui/$(id -u)/" + agentLabel + " >/dev/null 2>&1\nexec open '" + strings.ReplaceAll(url, "'", "") + "'\n"
}

func writeApp(url string) error {
	root := appPath()
	if isDesktopBundle(root) {
		return nil
	}
	tmp := root + ".new"
	_ = os.RemoveAll(tmp)
	for _, d := range []string{"Contents/MacOS", "Contents/Resources"} {
		if err := os.MkdirAll(filepath.Join(tmp, d), 0o755); err != nil {
			return err
		}
	}
	icns, err := appIcon()
	if err != nil {
		return err
	}
	files := []struct {
		path string
		data []byte
		mode os.FileMode
	}{
		{"Contents/Info.plist", []byte(appInfoPlist()), 0o644},
		{"Contents/MacOS/Khinetic", []byte(appLauncher(url)), 0o755},
		{"Contents/Resources/AppIcon.icns", icns, 0o644},
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(tmp, f.path), f.data, f.mode); err != nil {
			return err
		}
	}
	if err := os.RemoveAll(root); err != nil {
		return err
	}
	if err := os.Rename(tmp, root); err != nil {
		return err
	}
	if _, err := os.Stat(lsregister); err == nil {
		_ = exec.Command(lsregister, "-f", root).Run()
	}
	return nil
}

func removeApp() error {
	root := appPath()
	if _, err := os.Stat(root); err != nil || isDesktopBundle(root) {
		return nil
	}
	if _, err := os.Stat(lsregister); err == nil {
		_ = exec.Command(lsregister, "-u", root).Run()
	}
	return os.RemoveAll(root)
}

var iconSizes = []struct {
	kind string
	px   int
}{
	{"icp4", 16}, {"icp5", 32}, {"icp6", 64}, {"ic07", 128}, {"ic08", 256}, {"ic09", 512}, {"ic10", 1024},
	{"ic11", 32}, {"ic12", 64}, {"ic13", 256}, {"ic14", 512},
}

func appIcon() ([]byte, error) {
	cache := map[int][]byte{}
	var body bytes.Buffer
	for _, s := range iconSizes {
		data, ok := cache[s.px]
		if !ok {
			var b bytes.Buffer
			if err := png.Encode(&b, iconImage(s.px)); err != nil {
				return nil, err
			}
			data = b.Bytes()
			cache[s.px] = data
		}
		body.WriteString(s.kind)
		_ = binary.Write(&body, binary.BigEndian, uint32(len(data)+8))
		body.Write(data)
	}
	var out bytes.Buffer
	out.WriteString("icns")
	_ = binary.Write(&out, binary.BigEndian, uint32(body.Len()+8))
	out.Write(body.Bytes())
	return out.Bytes(), nil
}

type pt struct{ x, y float64 }

type lens struct {
	c1, c2 pt
	r      float64
}

func newLens(a, b pt, sagitta float64) lens {
	l := math.Hypot(b.x-a.x, b.y-a.y)
	r := (l*l/4 + sagitta*sagitta) / (2 * sagitta)
	mx, my := (a.x+b.x)/2, (a.y+b.y)/2
	nx, ny := -(b.y-a.y)/l, (b.x-a.x)/l
	d := r - sagitta
	return lens{pt{mx + nx*d, my + ny*d}, pt{mx - nx*d, my - ny*d}, r}
}

func (l lens) has(p pt) bool {
	return math.Hypot(p.x-l.c1.x, p.y-l.c1.y) <= l.r && math.Hypot(p.x-l.c2.x, p.y-l.c2.y) <= l.r
}

var sprout = []lens{
	newLens(pt{12, 3}, pt{12, 12}, 2.2),
	newLens(pt{12, 12}, pt{21, 12}, 2.2),
	newLens(pt{3, 12}, pt{12, 12}, 2.2),
}

func inSprout(p pt) bool {
	for _, l := range sprout {
		if l.has(p) {
			return true
		}
	}
	return math.Abs(p.x-12) <= 1.1 && p.y >= 12 && p.y <= 21 || math.Hypot(p.x-12, p.y-21) <= 1.1
}

func inRoundRect(x, y, x0, y0, size, radius float64) bool {
	cx := math.Max(x0+radius, math.Min(x, x0+size-radius))
	cy := math.Max(y0+radius, math.Min(y, y0+size-radius))
	return x >= x0 && x <= x0+size && y >= y0 && y <= y0+size && math.Hypot(x-cx, y-cy) <= radius
}

func iconImage(n int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	f := float64(n)
	body, margin := f*824/1024, f*100/1024
	radius := body * 0.225
	glyph := body * 0.62
	gx, gy := margin+(body-glyph)/2, margin+(body-glyph)/2
	top := color.NRGBA{0xD6, 0x55, 0x7E, 0xff}
	bottom := color.NRGBA{0xA8, 0x2F, 0x58, 0xff}
	const ss = 4
	for py := 0; py < n; py++ {
		t := (float64(py) - margin) / body
		t = math.Max(0, math.Min(1, t))
		bg := [3]float64{
			float64(top.R) + (float64(bottom.R)-float64(top.R))*t,
			float64(top.G) + (float64(bottom.G)-float64(top.G))*t,
			float64(top.B) + (float64(bottom.B)-float64(top.B))*t,
		}
		for px := 0; px < n; px++ {
			var cover, white float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					x := float64(px) + (float64(sx)+0.5)/ss
					y := float64(py) + (float64(sy)+0.5)/ss
					if !inRoundRect(x, y, margin, margin, body, radius) {
						continue
					}
					cover++
					if inSprout(pt{(x - gx) / glyph * 24, (y - gy) / glyph * 24}) {
						white++
					}
				}
			}
			if cover == 0 {
				continue
			}
			w := white / cover
			img.SetNRGBA(px, py, color.NRGBA{
				uint8(bg[0] + (255-bg[0])*w), uint8(bg[1] + (255-bg[1])*w), uint8(bg[2] + (255-bg[2])*w),
				uint8(255 * cover / (ss * ss)),
			})
		}
	}
	return img
}
