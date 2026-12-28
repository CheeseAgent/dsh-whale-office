package main

// GDI text rendering (not GDI+): the GDI+ flat API takes REAL (float) font
// sizes in XMM registers, which syscall.NewLazyDLL cannot pass; GDI's
// CreateFontW / DrawTextW are all-integer calls and work fine with a bundled
// private font (AddFontResourceExW FR_PRIVATE). Text is rasterised white on a
// black 32bpp DIB; the red channel is used as coverage and composited into
// the premultiplied RGBA canvas in the requested colour.

import (
	"image"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	pAddFontResourceExW = gdi32.NewProc("AddFontResourceExW")
	pCreateFontW        = gdi32.NewProc("CreateFontW")
	pSetTextColor       = gdi32.NewProc("SetTextColor")
	pSetBkMode          = gdi32.NewProc("SetBkMode")
	pDrawTextW          = user32.NewProc("DrawTextW")
	pEnumFontFamiliesExW = gdi32.NewProc("EnumFontFamiliesExW")
)

const (
	fwNormal = 400
	fwBold   = 700

	dtLeft      = 0x00000000
	dtCenter    = 0x00000001
	dtRight     = 0x00000002
	dtVCenter   = 0x00000004
	dtWordBreak = 0x00000010
	dtSingleLine = 0x00000020
	dtNoClip    = 0x00000100
	dtCalcRect  = 0x00000400
	dtNoPrefix  = 0x00000800
	dtEndEllipsis = 0x00008000

	defaultCharset  = 1
	outDefaultPrecis = 0
	clipDefaultPrecis = 0
	nonAntialiasedQuality = 3
	antialiasedQuality    = 4
	fixedPitch = 0x10
	ffDontCare = 0x00
	frPrivate = 0x10
)

type logFontW struct {
	Height         int32
	Width          int32
	Escapement     int32
	Orientation    int32
	Weight         int32
	Italic         byte
	Underline      byte
	StrikeOut      byte
	CharSet        byte
	OutPrecision   byte
	ClipPrecision  byte
	Quality        byte
	PitchAndFamily byte
	FaceName       [32]uint16
}

// TextOptions mirrors the WPF TextBlock properties used by the pet.
type TextOptions struct {
	PixelFont bool    // bundled Fusion Pixel; false = Microsoft YaHei UI
	SizeDip   float64 // WPF FontSize in DIPs
	Bold      bool
	ColorARGB uint32 // 0xAARRGGBB
	Align     int    // 0 near, 1 center, 2 far
	VAlign    int    // 0 near, 1 center
	Wrap      bool
	Ellipsis  bool
}

type fontKey struct {
	pixel bool
	bold  bool
	size  int32
}

// TextEngine owns the private font and a cached black 32bpp DIB used as the
// glyph coverage raster.
type TextEngine struct {
	loaded     bool
	fonts      map[fontKey]uintptr
	pixelFont  string
	uiFont     string
	scratchDC  uintptr
	scratchBmp uintptr
	scratchOld uintptr
	scratchPix []byte
	scratchW   int
	scratchH   int
}

var textEngine *TextEngine

var (
	enumFontNames     []string
	enumFontsCallback = syscall.NewCallback(func(elf, tm, ft, lp uintptr) uintptr {
		l := (*logFontW)(unsafe.Pointer(elf))
		enumFontNames = append(enumFontNames, syscall.UTF16ToString(l.FaceName[:]))
		return 1
	})
)

// resolvePixelFontFamily asks GDI for the real family name of the privately
// loaded bundled font. LOGFONT face names are limited to 31 characters while
// the bundled family name is 38 characters long ("Fusion Pixel 12px
// Proportional zh_hans"); CreateFontW only matches the truncated name GDI
// reports back through enumeration, otherwise it silently falls back to the
// system UI font.
func resolvePixelFontFamily() string {
	enumFontNames = enumFontNames[:0]
	dc, _, _ := pCreateCompatibleDC.Call(0)
	if dc == 0 {
		return ""
	}
	defer pDeleteDC.Call(dc)
	var lf logFontW
	lf.CharSet = defaultCharset
	pEnumFontFamiliesExW.Call(dc, uintptr(unsafe.Pointer(&lf)), enumFontsCallback, 0, 0)
	for _, name := range enumFontNames {
		if strings.HasPrefix(name, "Fusion Pixel") {
			return name
		}
	}
	return ""
}

func newTextEngine(assetsDir string) *TextEngine {
	te := &TextEngine{fonts: map[fontKey]uintptr{}}
	te.pixelFont = "Fusion Pixel 12px Proportional zh_hans"
	te.uiFont = "Microsoft YaHei UI"
	fontPath := assetsDir + `\fonts\fusion-pixel-12px-proportional-sc.ttf`
	added, _, _ := pAddFontResourceExW.Call(uintptr(unsafe.Pointer(utf16Ptr(fontPath))), uintptr(frPrivate), 0)
	if added == 0 {
		logf("private pixel font could not be loaded: %s", fontPath)
		te.pixelFont = te.uiFont
	} else if family := resolvePixelFontFamily(); family != "" {
		te.pixelFont = family
	} else {
		logf("private pixel font loaded but its GDI family was not enumerated; falling back to %s", te.uiFont)
		te.pixelFont = te.uiFont
	}
	te.loaded = true
	return te
}

func (te *TextEngine) ensureScratch(w, h int) bool {
	if te.scratchBmp != 0 && te.scratchW == w && te.scratchH == h {
		return true
	}
	te.releaseScratch()
	dc, _, _ := pCreateCompatibleDC.Call(0)
	if dc == 0 {
		return false
	}
	var bmi bitmapInfoHeader
	bmi.BiSize = 40
	bmi.BiWidth = int32(w)
	bmi.BiHeight = -int32(h) // top-down
	bmi.BiPlanes = 1
	bmi.BiBitCount = 32
	bmi.BiCompression = biRGB
	var bits uintptr
	bmp, _, _ := pCreateDIBSection.Call(dc, uintptr(unsafe.Pointer(&bmi)), uintptr(dibtRGBColors), uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == 0 {
		pDeleteDC.Call(dc)
		return false
	}
	old, _, _ := pSelectObject.Call(dc, bmp)
	te.scratchDC = dc
	te.scratchBmp = bmp
	te.scratchOld = old
	te.scratchW = w
	te.scratchH = h
	n := w * h * 4
	te.scratchPix = unsafe.Slice((*byte)(unsafe.Pointer(bits)), n)
	return true
}

func (te *TextEngine) releaseScratch() {
	if te.scratchDC != 0 {
		if te.scratchOld != 0 {
			pSelectObject.Call(te.scratchDC, te.scratchOld)
		}
		if te.scratchBmp != 0 {
			pDeleteObject.Call(te.scratchBmp)
		}
		pDeleteDC.Call(te.scratchDC)
	}
	te.scratchDC = 0
	te.scratchBmp = 0
	te.scratchOld = 0
	te.scratchW = 0
	te.scratchH = 0
	te.scratchPix = nil
}

func (te *TextEngine) font(opt TextOptions, dpi float64) uintptr {
	px := int32(opt.SizeDip * dpi)
	if px < 1 {
		px = 1
	}
	key := fontKey{pixel: opt.PixelFont, bold: opt.Bold, size: px}
	if h, ok := te.fonts[key]; ok {
		return h
	}
	face := te.uiFont
	if opt.PixelFont {
		face = te.pixelFont
	}
	var lf logFontW
	// Negative height requests a character (em-like) height in pixels.
	lf.Height = -px
	lf.Weight = fwNormal
	if opt.Bold {
		lf.Weight = fwBold
	}
	lf.CharSet = defaultCharset
	lf.OutPrecision = outDefaultPrecis
	lf.ClipPrecision = clipDefaultPrecis
	if opt.PixelFont {
		lf.Quality = nonAntialiasedQuality
	} else {
		lf.Quality = antialiasedQuality
	}
	lf.PitchAndFamily = fixedPitch | ffDontCare
	name16 := utf16.Encode([]rune(face))
	for i := 0; i < len(name16) && i < 31; i++ {
		lf.FaceName[i] = name16[i]
	}
	h, _, _ := pCreateFontW.Call(
		uintptr(lf.Height), uintptr(lf.Width), uintptr(lf.Escapement), uintptr(lf.Orientation),
		uintptr(lf.Weight), uintptr(lf.Italic), uintptr(lf.Underline), uintptr(lf.StrikeOut),
		uintptr(lf.CharSet), uintptr(lf.OutPrecision), uintptr(lf.ClipPrecision), uintptr(lf.Quality),
		uintptr(lf.PitchAndFamily), uintptr(unsafe.Pointer(&lf.FaceName[0])))
	if h != 0 {
		te.fonts[key] = h
	}
	return h
}

func textFlags(opt TextOptions) uint32 {
	var f uint32
	switch opt.Align {
	case 1:
		f |= dtCenter
	case 2:
		f |= dtRight
	}
	if opt.VAlign == 1 {
		f |= dtVCenter
	}
	if opt.Wrap {
		f |= dtWordBreak
	} else {
		f |= dtSingleLine
	}
	if opt.Ellipsis {
		f |= dtEndEllipsis
	}
	f |= dtNoPrefix
	f |= dtNoClip
	return f
}

// measureText returns the GDI measured size in DIPs. For wrapped text pass
// the available width; otherwise widthDip is clamped to 4096 DIPs.
func (te *TextEngine) measure(dc uintptr, text string, widthDip, dpi float64, opt TextOptions) (float64, float64) {
	if te == nil || !te.loaded || text == "" {
		return 0, 0
	}
	u16 := utf16.Encode([]rune(text))
	if len(u16) == 0 {
		return 0, 0
	}
	if dc == 0 {
		dc, _, _ = pCreateCompatibleDC.Call(0)
		if dc == 0 {
			return 0, 0
		}
		defer pDeleteDC.Call(dc)
	}
	hfont := te.font(opt, dpi)
	if hfont == 0 {
		return 0, 0
	}
	old, _, _ := pSelectObject.Call(dc, hfont)
	defer pSelectObject.Call(dc, old)
	widthPx := int32(widthDip * dpi)
	if widthPx <= 0 || widthPx > 8192 {
		widthPx = 8192
	}
	r := rect{Left: 0, Top: 0, Right: widthPx, Bottom: 0}
	f := textFlags(opt) | dtCalcRect
	if !opt.Wrap {
		r.Right = 0
		f = (f &^ dtWordBreak) | dtSingleLine | dtCalcRect | dtNoClip
	}
	pDrawTextW.Call(dc, uintptr(unsafe.Pointer(&u16[0])), uintptr(len(u16)), uintptr(unsafe.Pointer(&r)), uintptr(f))
	return float64(r.Right) / dpi, float64(r.Bottom-r.Top) / dpi
}

// drawText renders text inside the DIP rectangle (left, top, width, height)
// and returns the measured text size in DIPs. When height <= 0 the text's own
// measured height is used.
func (c *Canvas) drawText(te *TextEngine, text string, left, top, width, height, dpi float64, opt TextOptions) (float64, float64) {
	if te == nil || !te.loaded || text == "" {
		return 0, 0
	}
	u16 := utf16.Encode([]rune(text))
	if len(u16) == 0 {
		return 0, 0
	}
	if !te.ensureScratch(c.W, c.H) {
		return 0, 0
	}
	hfont := te.font(opt, dpi)
	if hfont == 0 {
		return 0, 0
	}
	dc := te.scratchDC
	clear(te.scratchPix)
	old, _, _ := pSelectObject.Call(dc, hfont)
	pSetBkMode.Call(dc, 1)          // TRANSPARENT
	pSetTextColor.Call(dc, 0x00FFFFFF) // white
	r := rect{Left: int32(roundF(left * dpi)), Top: int32(roundF(top * dpi)), Right: int32(roundF((left + width) * dpi)), Bottom: int32(roundF((top + height) * dpi))}
	f := textFlags(opt)
	pDrawTextW.Call(dc, uintptr(unsafe.Pointer(&u16[0])), uintptr(len(u16)), uintptr(unsafe.Pointer(&r)), uintptr(f))
	pSelectObject.Call(dc, old)
	// Composite coverage (red channel) in the drawn rectangle.
	a0 := float64((opt.ColorARGB >> 24) & 0xff)
	sr := float64((opt.ColorARGB >> 16) & 0xff)
	sg := float64((opt.ColorARGB >> 8) & 0xff)
	sb := float64(opt.ColorARGB & 0xff)
	x0, y0, x1, y1 := int(r.Left), int(r.Top), int(r.Right), int(r.Bottom)
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > c.W {
		x1 = c.W
	}
	if y1 > c.H {
		y1 = c.H
	}
	for py := y0; py < y1; py++ {
		for px := x0; px < x1; px++ {
			cov := te.scratchPix[(py*c.W+px)*4] // red = coverage for white-on-black
			if cov == 0 {
				continue
			}
			a := float64(cov) * a0 / (255.0 * 255.0)
			di := (py*c.W + px) * 4
			blendSrcOver(c.Pix, di, sr*a, sg*a, sb*a, a)
		}
	}
	return float64(r.Right-r.Left) / dpi, float64(r.Bottom-r.Top) / dpi
}

func (te *TextEngine) close() {
	if te == nil {
		return
	}
	te.releaseScratch()
	for _, h := range te.fonts {
		pDeleteObject.Call(h)
	}
	te.fonts = map[fontKey]uintptr{}
}

func roundF(v float64) float64 {
	if v < 0 {
		return -roundF(-v)
	}
	return float64(int64(v + 0.5))
}

// keep imports used across builds
var _ = image.Rect
var _ = syscall.UTF16PtrFromString
