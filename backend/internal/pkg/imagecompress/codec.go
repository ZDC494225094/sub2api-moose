// Package imagecompress optimizes inline gateway image inputs. Failed or
// unsuitable conversions always leave the original bytes available for forwarding.
package imagecompress

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/pkg/imagemime"
	"github.com/gen2brain/webp"
	webpdecoder "golang.org/x/image/webp"
)

const (
	maxPixels    = 16_777_216
	maxFileBytes = 16 << 20
	maxBodyBytes = 48 << 20
	maxImages    = 8
)

// One encoder per process. Contention falls back to the original immediately.
var encoder = make(chan struct{}, 1)

type Result struct {
	From       string `json:"from"`
	To         string `json:"to"`
	Before     int    `json:"before"`
	After      int    `json:"after"`
	Status     string `json:"status"`
	DurationMS int64  `json:"duration_ms"`
}

type batch struct {
	ctx      context.Context
	minBytes int
	prepared bool
	deadline time.Time
	results  []Result
}

func (b *batch) convert(data []byte, mime string) []byte {
	start := time.Now()
	res := Result{From: mime, To: mime, Before: len(data), After: len(data)}
	var out []byte
	switch {
	case b.prepared:
		res.Status = "client"
	case len(data) < b.minBytes:
		res.Status = "small"
	case len(data) > maxFileBytes || imagemime.Sniff(data) != mime:
		res.Status = "skipped"
	case b.ctx.Err() != nil || start.After(b.deadline):
		res.Status = "busy"
	default:
		out, res.Status = transcode(b.ctx, data, mime)
	}
	if out != nil {
		res.To = "image/webp"
		res.After = len(out)
	}
	res.DurationMS = time.Since(start).Milliseconds()
	b.results = append(b.results, res)
	return out
}

// Reject animated, color-managed and oriented inputs when conversion could
// discard information needed for correct display. Do not flatten animation.
func sourceConfig(data []byte, mime string) (image.Config, error) {
	r := bytes.NewReader(data)
	switch mime {
	case "image/jpeg":
		if !bytes.Contains(data, []byte("Exif\x00\x00")) && !bytes.Contains(data, []byte("ICC_PROFILE\x00")) {
			return jpeg.DecodeConfig(r)
		}
	case "image/png":
		if len(data) > 24 && data[24] <= 8 && !bytes.Contains(data, []byte("acTL")) && !bytes.Contains(data, []byte("eXIf")) && !bytes.Contains(data, []byte("iCCP")) {
			return png.DecodeConfig(r)
		}
	case "image/webp":
		// Only lossless inputs benefit from a second WebP encode. Avoid generational loss.
		for pos := 12; pos+8 <= len(data); {
			chunk := string(data[pos : pos+4])
			n := int64(binary.LittleEndian.Uint32(data[pos+4:]))
			if n > int64(len(data)-pos-8) {
				break
			}
			if chunk == "VP8X" && n >= 1 && data[pos+8]&0x2a != 0 {
				break
			}
			if chunk == "VP8L" {
				return webpdecoder.DecodeConfig(r)
			}
			if chunk != "VP8X" {
				break
			}
			pos += 8 + int(n+n%2)
		}
	}
	return image.Config{}, image.ErrFormat
}

func transcode(ctx context.Context, data []byte, mime string) (out []byte, status string) {
	select {
	case encoder <- struct{}{}:
		defer func() { <-encoder }()
	default:
		return nil, "busy"
	}
	defer func() {
		if recover() != nil {
			out, status = nil, "failed"
		}
	}()
	cfg, err := sourceConfig(data, mime)
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 16383 || cfg.Height > 16383 || cfg.Width > maxPixels/cfg.Height {
		return nil, "skipped"
	}
	scope, release := httputil.WithRequestBodyMemoryScope(ctx)
	defer release()
	if httputil.ReserveRequestBodyMemory(scope, int64(cfg.Width*cfg.Height)*32+int64(len(data))*2) != nil {
		return nil, "busy"
	}
	var src image.Image
	r := bytes.NewReader(data)
	switch mime {
	case "image/png":
		src, err = png.Decode(r)
	case "image/jpeg":
		src, err = jpeg.Decode(r)
	case "image/webp":
		src, err = webpdecoder.Decode(r)
	}
	if err != nil || src == nil || src.Bounds() != image.Rect(0, 0, cfg.Width, cfg.Height) {
		return nil, "failed"
	}
	if ctx.Err() != nil {
		return nil, "busy"
	}
	original := toNRGBA(src)
	var buf bytes.Buffer
	if err = webp.Encode(&buf, original, webp.Options{Quality: 90, Method: 1}); err != nil || buf.Len() == 0 {
		return nil, "failed"
	}
	if buf.Len()*100 >= len(data)*95 {
		return nil, "original"
	}
	decoded, err := webpdecoder.Decode(bytes.NewReader(buf.Bytes()))
	if err != nil || decoded.Bounds() != original.Bounds() {
		return nil, "failed"
	}
	if !qualityOK(original, webpPixels(decoded)) {
		return nil, "quality"
	}
	return buf.Bytes(), "compressed"
}

// VP8 uses studio-range BT.601. Go's image.YCbCr conversion assumes the
// full JPEG range, which would fail the quality check even for white text.
func webpPixels(decoded image.Image) *image.NRGBA {
	var planes *image.YCbCr
	var alpha *image.NYCbCrA
	switch img := decoded.(type) {
	case *image.YCbCr:
		planes = img
	case *image.NYCbCrA:
		planes, alpha = &img.YCbCr, img
	default:
		return toNRGBA(decoded)
	}
	channel := func(v int) byte { return byte(min(255, max(0, (v+128)>>8))) }
	dst := image.NewNRGBA(planes.Rect)
	for y := planes.Rect.Min.Y; y < planes.Rect.Max.Y; y++ {
		for x := planes.Rect.Min.X; x < planes.Rect.Max.X; x++ {
			luma := 298 * (int(planes.Y[planes.YOffset(x, y)]) - 16)
			ci := planes.COffset(x, y)
			cb, cr := int(planes.Cb[ci])-128, int(planes.Cr[ci])-128
			i := dst.PixOffset(x, y)
			dst.Pix[i] = channel(luma + 409*cr)
			dst.Pix[i+1] = channel(luma - 100*cb - 208*cr)
			dst.Pix[i+2] = channel(luma + 516*cb)
			dst.Pix[i+3] = 255
			if alpha != nil {
				dst.Pix[i+3] = alpha.A[alpha.AOffset(x, y)]
			}
		}
	}
	return dst
}

func toNRGBA(src image.Image) *image.NRGBA {
	if img, ok := src.(*image.NRGBA); ok {
		return img
	}
	dst := image.NewNRGBA(src.Bounds())
	draw.Draw(dst, dst.Bounds(), src, src.Bounds().Min, draw.Src)
	return dst
}

// Match the browser's 16x16 detail check. Weight color by opacity and require
// identical alpha so a blank background cannot hide damaged text or edges.
func qualityOK(a, b *image.NRGBA) bool {
	w, h := a.Rect.Dx(), a.Rect.Dy()
	var total float64
	for y := 0; y < h; y += 16 {
		for x := 0; x < w; x += 16 {
			bottom, right := min(y+16, h), min(x+16, w)
			var color, luma float64
			for row := y; row < bottom; row++ {
				for col := x; col < right; col++ {
					i, j := row*a.Stride+4*col, row*b.Stride+4*col
					if a.Pix[i+3] != b.Pix[j+3] {
						return false
					}
					alpha := float64(a.Pix[i+3]) / 255
					dr := (float64(a.Pix[i]) - float64(b.Pix[j])) * alpha
					dg := (float64(a.Pix[i+1]) - float64(b.Pix[j+1])) * alpha
					db := (float64(a.Pix[i+2]) - float64(b.Pix[j+2])) * alpha
					dy := 0.299*dr + 0.587*dg + 0.114*db
					color += (dr*dr + dg*dg + db*db) / 3
					luma += dy * dy
				}
			}
			n := float64((bottom - y) * (right - x))
			if color > 14*14*n || luma > 8*8*n {
				return false
			}
			total += color
		}
	}
	return total <= 4.5*4.5*float64(w*h)
}
