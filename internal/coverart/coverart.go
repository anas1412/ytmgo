package coverart

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"strings"
	"sync"
	"time"
)

var CellAspect = 2.4

const (
	fetchTimeout = 15 * time.Second
	maxCached    = 24
)

var client = &http.Client{Timeout: fetchTimeout}

var (
	mu     sync.Mutex
	cache  = map[string]image.Image{}
	recent []string
)

func Load(url string) (image.Image, error) {
	if url == "" {
		return nil, fmt.Errorf("no cover art for this track")
	}

	mu.Lock()
	if img, ok := cache[url]; ok {
		mu.Unlock()
		return img, nil
	}
	mu.Unlock()

	resp, err := client.Get(url)
	if err != nil {
		return nil, fmt.Errorf("fetch cover: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch cover: HTTP %d", resp.StatusCode)
	}
	img, _, err := image.Decode(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("decode cover: %w", err)
	}

	mu.Lock()
	cache[url] = img
	recent = append(recent, url)
	for len(recent) > maxCached {
		delete(cache, recent[0])
		recent = recent[1:]
	}
	mu.Unlock()
	return img, nil
}

type RGB struct{ R, G, B uint8 }

func (c RGB) Hex() string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

type Cell struct{ Top, Bottom RGB }

func Grid(img image.Image, cellW, cellH int) [][]Cell {
	if img == nil || cellW < 1 || cellH < 1 {
		return nil
	}
	b := img.Bounds()
	srcW, srcH := b.Dx(), b.Dy()
	if srcW < 1 || srcH < 1 {
		return nil
	}

	maxPxW, maxPxH := cellW, cellH*2
	pxW := maxPxW
	pxH := int(float64(pxW) * float64(srcH) / float64(srcW) * 2 / CellAspect)
	if pxH > maxPxH {
		pxH = maxPxH
		pxW = int(float64(pxH) * float64(srcW) / float64(srcH) * CellAspect / 2)
		if pxW > maxPxW {
			pxW = maxPxW
		}
	}
	if pxW < 1 || pxH < 1 {
		return nil
	}
	pxH -= pxH % 2
	if pxH < 2 {
		pxH = 2
	}

	rows := make([][]Cell, 0, pxH/2)
	for y := 0; y < pxH; y += 2 {
		row := make([]Cell, 0, pxW)
		for x := 0; x < pxW; x++ {
			row = append(row, Cell{
				Top:    sample(img, b, x, y, pxW, pxH),
				Bottom: sample(img, b, x, y+1, pxW, pxH),
			})
		}
		rows = append(rows, row)
	}
	return rows
}

func sample(img image.Image, b image.Rectangle, x, y, outW, outH int) RGB {
	x0 := b.Min.X + x*b.Dx()/outW
	x1 := b.Min.X + (x+1)*b.Dx()/outW
	y0 := b.Min.Y + y*b.Dy()/outH
	y1 := b.Min.Y + (y+1)*b.Dy()/outH
	if x1 <= x0 {
		x1 = x0 + 1
	}
	if y1 <= y0 {
		y1 = y0 + 1
	}

	var rs, gs, bs, n uint64
	for yy := y0; yy < y1 && yy < b.Max.Y; yy++ {
		for xx := x0; xx < x1 && xx < b.Max.X; xx++ {
			r, g, bl, _ := img.At(xx, yy).RGBA()
			rs += uint64(r >> 8)
			gs += uint64(g >> 8)
			bs += uint64(bl >> 8)
			n++
		}
	}
	if n == 0 {
		return RGB{}
	}
	return RGB{uint8(rs / n), uint8(gs / n), uint8(bs / n)}
}

const HalfBlock = "▀"

func Describe(rows [][]Cell) (w, h int) {
	if len(rows) == 0 {
		return 0, 0
	}
	return len(rows[0]), len(rows)
}

func Blank(n int) string {
	if n < 1 {
		return ""
	}
	return strings.Repeat(" ", n)
}
