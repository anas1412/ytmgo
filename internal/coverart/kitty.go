package coverart

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"os"
	"strings"
	"sync"
)

const CoverImageID = 1337

const AlbumImageID = 1338

const chunkSize = 4096

func KittySupported() bool {
	if os.Getenv("TMUX") != "" || strings.HasPrefix(os.Getenv("TERM"), "screen") {
		return false
	}
	if os.Getenv("KITTY_WINDOW_ID") != "" {
		return true
	}
	switch strings.ToLower(os.Getenv("TERM_PROGRAM")) {
	case "ghostty", "wezterm":
		return true
	}
	term := strings.ToLower(os.Getenv("TERM"))
	return strings.Contains(term, "kitty") || strings.Contains(term, "ghostty")
}

type transmitEntry struct{ key, esc string }

var (
	transmitMu    sync.Mutex
	transmitCache = map[int]transmitEntry{}
)

func KittyTransmitCached(img image.Image, key string, cols, rows, id int) (string, error) {
	full := fmt.Sprintf("%s|%d|%d", key, cols, rows)
	transmitMu.Lock()
	if e, ok := transmitCache[id]; ok && e.key == full {
		esc := e.esc
		transmitMu.Unlock()
		return esc, nil
	}
	transmitMu.Unlock()

	esc, err := KittyTransmitID(img, cols, rows, id)
	if err != nil {
		return "", err
	}
	transmitMu.Lock()
	transmitCache[id] = transmitEntry{key: full, esc: esc}
	transmitMu.Unlock()
	return esc, nil
}

func KittyTransmit(img image.Image, cols, rows int) (string, error) {
	return KittyTransmitID(img, cols, rows, CoverImageID)
}

func KittyTransmitID(img image.Image, cols, rows, id int) (string, error) {
	if img == nil || cols < 1 || rows < 1 {
		return "", fmt.Errorf("nothing to transmit")
	}

	scaled := fit(img, cols*10, rows*22)

	var buf bytes.Buffer
	if err := png.Encode(&buf, scaled); err != nil {
		return "", fmt.Errorf("encode cover: %w", err)
	}
	payload := base64.StdEncoding.EncodeToString(buf.Bytes())

	var out strings.Builder
	first := true
	for len(payload) > 0 {
		n := min(chunkSize, len(payload))
		chunk := payload[:n]
		payload = payload[n:]
		more := 0
		if len(payload) > 0 {
			more = 1
		}
		if first {
			fmt.Fprintf(&out, "\x1b_Ga=t,f=100,i=%d,q=2,m=%d;%s\x1b\\",
				id, more, chunk)
			first = false
			continue
		}
		fmt.Fprintf(&out, "\x1b_Gm=%d;%s\x1b\\", more, chunk)
	}
	return out.String(), nil
}

func KittyDisplay(cols, rows int) string {
	return KittyDisplayID(cols, rows, CoverImageID)
}

func KittyDisplayID(cols, rows, id int) string {
	return fmt.Sprintf("\x1b_Ga=p,i=%d,p=1,c=%d,r=%d,C=1,q=2\x1b\\",
		id, cols, rows)
}

func KittyClear() string {
	return KittyClearID(CoverImageID)
}

func KittyClearID(id int) string {
	return fmt.Sprintf("\x1b_Ga=d,d=I,i=%d,q=2\x1b\\", id)
}

func fit(img image.Image, maxW, maxH int) image.Image {
	b := img.Bounds()
	srcW, srcH := b.Dx(), b.Dy()
	if srcW < 1 || srcH < 1 || (srcW <= maxW && srcH <= maxH) {
		return img
	}
	dstW, dstH := srcW, srcH
	if dstW > maxW {
		dstH = dstH * maxW / dstW
		dstW = maxW
	}
	if dstH > maxH {
		dstW = dstW * maxH / dstH
		dstH = maxH
	}
	if dstW < 1 {
		dstW = 1
	}
	if dstH < 1 {
		dstH = 1
	}

	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	for y := 0; y < dstH; y++ {
		for x := 0; x < dstW; x++ {
			c := sample(img, b, x, y, dstW, dstH)
			i := dst.PixOffset(x, y)
			dst.Pix[i] = c.R
			dst.Pix[i+1] = c.G
			dst.Pix[i+2] = c.B
			dst.Pix[i+3] = 0xff
		}
	}
	return dst
}
