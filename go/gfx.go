package main

// Software compositor for the Go port of dsh-whale-office.
//
// Everything is kept in premultiplied RGBA8 (the same layout as image.RGBA).
// The layered window expects premultiplied BGRA8, converted in layer.go.
// All draw coordinates are Windows DIPs (like the WPF Canvas), so the same
// numbers as the PowerShell script can be used directly; the caller passes
// the current DPI scale when creating the Canvas and Draw* multiplies by it.

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
)

// Sprite is a small tight-premultiplied RGBA image (one animation frame).
type Sprite struct {
	W, H int
	Pix  []byte // RGBA premultiplied, 4 bytes per pixel, row-major
}

// Canvas is an opaque alpha-composited render target in device pixels.
type Canvas struct {
	W, H int
	Pix  []byte // RGBA premultiplied
}

func newCanvas(w, h int) *Canvas {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	return &Canvas{W: w, H: h, Pix: make([]byte, w*h*4)}
}

func (c *Canvas) Clear() {
	for i := range c.Pix {
		c.Pix[i] = 0
	}
}

// loadPNG decodes a PNG into a premultiplied RGBA sprite.
func loadPNG(path string) (*Sprite, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil, errors.New("empty PNG: " + path)
	}
	s := &Sprite{W: w, H: h, Pix: make([]byte, w*h*4)}
	// Premultiply manually so any image.Image implementation (NRGBA, RGBA,
	// Paletted, Gray) behaves identically. RGBA images decoded by Go are
	// already premultiplied; use color.RGBA's RGBA() values which are
	// premultiplied 16-bit.
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			a := uint32(c.A)
			dst := (y*w + x) * 4
			if a == 255 {
				s.Pix[dst] = c.R
				s.Pix[dst+1] = c.G
				s.Pix[dst+2] = c.B
				s.Pix[dst+3] = 255
			} else if a == 0 {
				// already zero
			} else {
				s.Pix[dst] = byte((uint32(c.R)*a + 127) / 255)
				s.Pix[dst+1] = byte((uint32(c.G)*a + 127) / 255)
				s.Pix[dst+2] = byte((uint32(c.B)*a + 127) / 255)
				s.Pix[dst+3] = byte(a)
			}
		}
	}
	return s, nil
}

// crop returns a tight copy of a sub-rectangle (frame) of a sheet.
func (s *Sprite) crop(x, y, w, h int) *Sprite {
	out := &Sprite{W: w, H: h, Pix: make([]byte, w*h*4)}
	for row := 0; row < h; row++ {
		sy := y + row
		if sy < 0 || sy >= s.H {
			continue
		}
		for col := 0; col < w; col++ {
			sx := x + col
			if sx < 0 || sx >= s.W {
				continue
			}
			si := (sy*s.W + sx) * 4
			di := (row*w + col) * 4
			copy(out.Pix[di:di+4], s.Pix[si:si+4])
		}
	}
	return out
}

// clone returns a deep copy.
func (s *Sprite) clone() *Sprite {
	out := &Sprite{W: s.W, H: s.H, Pix: make([]byte, len(s.Pix))}
	copy(out.Pix, s.Pix)
	return out
}

// savePNG writes a canvas as non-premultiplied RGBA PNG (for debug renders).
func (c *Canvas) savePNG(path string) error {
	img := image.NewNRGBA(image.Rect(0, 0, c.W, c.H))
	for y := 0; y < c.H; y++ {
		for x := 0; x < c.W; x++ {
			si := (y*c.W + x) * 4
			r, g, b, a := c.Pix[si], c.Pix[si+1], c.Pix[si+2], c.Pix[si+3]
			di := y*img.Stride + x*4
			if a == 0 {
				continue
			}
			if a == 255 {
				img.Pix[di] = r
				img.Pix[di+1] = g
				img.Pix[di+2] = b
				img.Pix[di+3] = 255
				continue
			}
			// un-premultiply
			img.Pix[di] = byte(minInt(255, (int(r)*255+int(a)/2)/int(a)))
			img.Pix[di+1] = byte(minInt(255, (int(g)*255+int(a)/2)/int(a)))
			img.Pix[di+2] = byte(minInt(255, (int(b)*255+int(a)/2)/int(a)))
			img.Pix[di+3] = a
		}
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	enc := png.Encoder{CompressionLevel: png.DefaultCompression}
	err = enc.Encode(f, img)
	cerr := f.Close()
	if err != nil {
		return err
	}
	return cerr
}

// DrawOpts controls scaling / mirror / opacity for a single sprite draw.
type DrawOpts struct {
	Nearest bool
	FlipX   bool
	Opacity float64 // 1.0 = opaque
}

// DrawSprite draws src scaled into the DIP rectangle (left, top, width, height)
// on a canvas whose device pixel scale is DPI. Positions are rounded to whole
// device pixels (WPF SnapsToDevicePixels/UseLayoutRounding behaviour).
func (c *Canvas) DrawSprite(src *Sprite, left, top, width, height, dpi float64, opt DrawOpts) {
	if src == nil || src.W <= 0 || src.H <= 0 {
		return
	}
	op := opt.Opacity
	if op <= 0 {
		return
	}
	if op > 1 {
		op = 1
	}
	x0 := int(math.Round(left * dpi))
	y0 := int(math.Round(top * dpi))
	w := int(math.Round(width * dpi))
	h := int(math.Round(height * dpi))
	if w <= 0 || h <= 0 {
		return
	}
	c.drawSpritePix(src, x0, y0, w, h, opt.Nearest, opt.FlipX, op)
}

// DrawSpritePixels draws into an explicit device-pixel rectangle.
func (c *Canvas) DrawSpritePixels(src *Sprite, x0, y0, w, h int, nearest, flipX bool, opacity float64) {
	if src == nil || w <= 0 || h <= 0 || opacity <= 0 {
		return
	}
	if opacity > 1 {
		opacity = 1
	}
	c.drawSpritePix(src, x0, y0, w, h, nearest, flipX, opacity)
}

func (c *Canvas) drawSpritePix(src *Sprite, x0, y0, w, h int, nearest, flipX bool, opacity float64) {
	sw, sh := src.W, src.H
	// clip dest range
	dx0, dy0, dx1, dy1 := x0, y0, x0+w, y0+h
	if dx0 < 0 {
		dx0 = 0
	}
	if dy0 < 0 {
		dy0 = 0
	}
	if dx1 > c.W {
		dx1 = c.W
	}
	if dy1 > c.H {
		dy1 = c.H
	}
	if dx0 >= dx1 || dy0 >= dy1 {
		return
	}
	sxScale := float64(sw) / float64(w)
	syScale := float64(sh) / float64(h)
	op256 := uint32(math.Round(opacity * 256))
	if op256 > 256 {
		op256 = 256
	}
	if nearest {
		for dy := dy0; dy < dy1; dy++ {
			v := (float64(dy-y0) + 0.5) * syScale
			sy := int(v)
			if sy < 0 {
				sy = 0
			}
			if sy >= sh {
				sy = sh - 1
			}
			rowBase := sy * sw * 4
			dstRow := (dy*c.W + dx0) * 4
			for dx := dx0; dx < dx1; dx++ {
				u := (float64(dx-x0) + 0.5) * sxScale
				sx := int(u)
				if flipX {
					sx = sw - 1 - sx
				}
				if sx < 0 {
					sx = 0
				}
				if sx >= sw {
					sx = sw - 1
				}
				si := rowBase + sx*4
				sa := uint32(src.Pix[si+3])
				if sa == 0 {
					dstRow += 4
					continue
				}
				if op256 != 256 {
					sa = (sa*op256 + 128) >> 8
					if sa == 0 {
						dstRow += 4
						continue
					}
				}
				sr := uint32(src.Pix[si])
				sg := uint32(src.Pix[si+1])
				sb := uint32(src.Pix[si+2])
				if op256 != 256 {
					sr = (sr*op256 + 128) >> 8
					sg = (sg*op256 + 128) >> 8
					sb = (sb*op256 + 128) >> 8
				}
				blendPixel(c.Pix, dstRow, sr, sg, sb, sa)
				dstRow += 4
			}
		}
		return
	}
	// bilinear on premultiplied channels
	for dy := dy0; dy < dy1; dy++ {
		fy := (float64(dy-y0)+0.5)*syScale - 0.5
		iy0 := int(math.Floor(fy))
		wy := fy - float64(iy0)
		iy1 := iy0 + 1
		if iy0 < 0 {
			iy0 = 0
		}
		if iy1 < 0 {
			iy1 = 0
		}
		if iy0 >= sh {
			iy0 = sh - 1
		}
		if iy1 >= sh {
			iy1 = sh - 1
		}
		if wy < 0 {
			wy = 0
		}
		if wy > 1 {
			wy = 1
		}
		dstRow := (dy*c.W + dx0) * 4
		for dx := dx0; dx < dx1; dx++ {
			fx := (float64(dx-x0)+0.5)*sxScale - 0.5
			ix0 := int(math.Floor(fx))
			wx := fx - float64(ix0)
			ix1 := ix0 + 1
			if ix0 < 0 {
				ix0 = 0
			}
			if ix1 < 0 {
				ix1 = 0
			}
			if ix0 >= sw {
				ix0 = sw - 1
			}
			if ix1 >= sw {
				ix1 = sw - 1
			}
			if wx < 0 {
				wx = 0
			}
			if wx > 1 {
				wx = 1
			}
			a00 := (iy0*sw + ix0) * 4
			a01 := (iy0*sw + ix1) * 4
			a10 := (iy1*sw + ix0) * 4
			a11 := (iy1*sw + ix1) * 4
			p := src.Pix
			var r, g, b, a float64
			w00 := (1 - wx) * (1 - wy)
			w01 := wx * (1 - wy)
			w10 := (1 - wx) * wy
			w11 := wx * wy
			r = float64(p[a00])*w00 + float64(p[a01])*w01 + float64(p[a10])*w10 + float64(p[a11])*w11
			g = float64(p[a00+1])*w00 + float64(p[a01+1])*w01 + float64(p[a10+1])*w10 + float64(p[a11+1])*w11
			b = float64(p[a00+2])*w00 + float64(p[a01+2])*w01 + float64(p[a10+2])*w10 + float64(p[a11+2])*w11
			a = float64(p[a00+3])*w00 + float64(p[a01+3])*w01 + float64(p[a10+3])*w10 + float64(p[a11+3])*w11
			if op256 != 256 {
				r = r * float64(op256) / 256.0
				g = g * float64(op256) / 256.0
				b = b * float64(op256) / 256.0
				a = a * float64(op256) / 256.0
			}
			blendPixel(c.Pix, dstRow, uint32(r+0.5), uint32(g+0.5), uint32(b+0.5), uint32(a+0.5))
			dstRow += 4
		}
	}
}

// blendPixel composites a premultiplied source over an opaque/transparent
// premultiplied destination in place.
func blendPixel(dst []byte, di int, sr, sg, sb, sa uint32) {
	if sa > 255 {
		sa = 255
	}
	if sa == 0 {
		return
	}
	if sa == 255 {
		dst[di] = byte(sr)
		dst[di+1] = byte(sg)
		dst[di+2] = byte(sb)
		dst[di+3] = 255
		return
	}
	inv := 256 - (sa * 256 / 255) // ~ (1 - a)
	if inv > 255 {
		inv = 255
	}
	dst[di] = byte(minInt(255, int(sr)+((int(dst[di])*int(inv))>>8)))
	dst[di+1] = byte(minInt(255, int(sg)+((int(dst[di+1])*int(inv))>>8)))
	dst[di+2] = byte(minInt(255, int(sb)+((int(dst[di+2])*int(inv))>>8)))
	dst[di+3] = byte(minInt(255, int(sa)+((int(dst[di+3])*int(inv))>>8)))
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// premul implements the Porter-Duff "source over" for a flat premultiplied
// colour: out = src + dst*(1 - src.a).
func blendSrcOver(dst []byte, di int, r, g, b, a float64) {
	if a <= 0 {
		return
	}
	inv := 1 - a
	dst[di] = byte(clamp255(float64(dst[di])*inv + r + 0.5))
	dst[di+1] = byte(clamp255(float64(dst[di+1])*inv + g + 0.5))
	dst[di+2] = byte(clamp255(float64(dst[di+2])*inv + b + 0.5))
	dst[di+3] = byte(clamp255(float64(dst[di+3])*inv + a*255 + 0.5))
}

func clamp255(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return v
}

// fillRoundRect composites a solid colour (straight ARGB bytes, 0-255) with
// optional rounded corners (radius in device pixels) onto the canvas.
func (c *Canvas) FillRoundRect(x, y, w, h, radius float64, straightR, straightG, straightB, straightA byte) {
	ax := int(math.Floor(x))
	ay := int(math.Floor(y))
	ax1 := int(math.Ceil(x + w))
	ay1 := int(math.Ceil(y + h))
	if ax < 0 {
		ax = 0
	}
	if ay < 0 {
		ay = 0
	}
	if ax1 > c.W {
		ax1 = c.W
	}
	if ay1 > c.H {
		ay1 = c.H
	}
	af := float64(straightA) / 255.0
	r := float64(straightR) * af
	g := float64(straightG) * af
	b := float64(straightB) * af
	rr := radius
	for py := ay; py < ay1; py++ {
		fy := float64(py) + 0.5
		for px := ax; px < ax1; px++ {
			fx := float64(px) + 0.5
			cov := 1.0
			if rr > 0 {
				// distance from rounded corner centres
				cx := fx
				cy := fy
				if fx < x+rr {
					cx = x + rr
				} else if fx > x+w-rr {
					cx = x + w - rr
				}
				if fy < y+rr {
					cy = y + rr
				} else if fy > y+h-rr {
					cy = y + h - rr
				}
				dx := fx - cx
				dy := fy - cy
				d := math.Sqrt(dx*dx + dy*dy)
				if d > rr {
					cov = rr + 0.5 - d
				}
				if cov <= 0 {
					continue
				}
				if cov > 1 {
					cov = 1
				}
			}
			di := (py*c.W + px) * 4
			blendPixel(c.Pix, di, uint32(r*cov+0.5), uint32(g*cov+0.5), uint32(b*cov+0.5), uint32(float64(straightA)*cov+0.5))
		}
	}
}

// FillEllipseRadial draws the soft contact shadow ellipses (radial gradient
// from straight RGBA (r,g,b,a) at centre to alpha 0 at the rim).
func (c *Canvas) FillEllipseRadial(cx, cy, rx, ry float64, r, g, b, a byte) {
	x0 := int(math.Floor(cx - rx))
	x1 := int(math.Ceil(cx + rx))
	y0 := int(math.Floor(cy - ry))
	y1 := int(math.Ceil(cy + ry))
	for py := y0; py <= y1; py++ {
		if py < 0 || py >= c.H {
			continue
		}
		for px := x0; px <= x1; px++ {
			if px < 0 || px >= c.W {
				continue
			}
			dx := (float64(px) + 0.5 - cx) / rx
			dy := (float64(py) + 0.5 - cy) / ry
			d := dx*dx + dy*dy
			if d >= 1 {
				continue
			}
			// WPF RadialGradientBrush interpolates alpha linearly from centre
			// (offset 0) to rim (offset 1); edge coverage approximates AA.
			cov := 1 - math.Sqrt(d)
			aa := float64(a) * cov
			af := aa / 255.0
			di := (py*c.W + px) * 4
			blendSrcOver(c.Pix, di, float64(r)*af, float64(g)*af, float64(b)*af, af)
		}
	}
}

// FillEllipse draws a flat antialiased ellipse (used by sub-whale shadows).
func (c *Canvas) FillEllipse(cx, cy, rx, ry float64, r, g, b, a byte) {
	x0 := int(math.Floor(cx - rx - 1))
	x1 := int(math.Ceil(cx + rx + 1))
	y0 := int(math.Floor(cy - ry - 1))
	y1 := int(math.Ceil(cy + ry + 1))
	af := float64(a) / 255.0
	for py := y0; py <= y1; py++ {
		if py < 0 || py >= c.H {
			continue
		}
		for px := x0; px <= x1; px++ {
			if px < 0 || px >= c.W {
				continue
			}
			dx := (float64(px) + 0.5 - cx) / rx
			dy := (float64(py) + 0.5 - cy) / ry
			d := math.Sqrt(dx*dx + dy*dy)
			if d >= 1 {
				continue
			}
			// approximate edge coverage
			cov := 1.0
			if d > 0.95 {
				cov = (1 - d) / 0.05
			}
			di := (py*c.W + px) * 4
			blendPixel(c.Pix, di, uint32(float64(r)*af*cov+0.5), uint32(float64(g)*af*cov+0.5), uint32(float64(b)*af*cov+0.5), uint32(float64(a)*cov+0.5))
		}
	}
}
