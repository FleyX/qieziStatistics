package sites

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	mathrand "math/rand/v2"
	"sync"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

type captchas struct {
	mu        sync.Mutex
	now       func() time.Time
	expires   map[string]time.Time
	nextSweep time.Time
}

func (c *captchas) issue() (string, error) {
	code := rand.Text()[:5]
	data, err := render(code)
	if err != nil {
		return "", err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	if !now.Before(c.nextSweep) {
		for key, expiry := range c.expires {
			if !expiry.After(now) {
				delete(c.expires, key)
			}
		}
		c.nextSweep = now.Add(time.Minute)
	}
	c.expires[code] = now.Add(5 * time.Minute)
	return data, nil
}

// The legacy request contains only the answer, without a session or challenge ID.
func (c *captchas) consume(code string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	expiry, ok := c.expires[code]
	delete(c.expires, code)
	return ok && c.now().Before(expiry)
}

var captchaFont = sync.OnceValues(func() (*opentype.Font, error) {
	return opentype.Parse(gobold.TTF)
})

func render(code string) (string, error) {
	f, err := captchaFont()
	if err != nil {
		return "", err
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: 46, DPI: 72})
	if err != nil {
		return "", err
	}
	defer face.Close()
	img := image.NewRGBA(image.Rect(0, 0, 200, 100))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	d := font.Drawer{Dst: img, Face: face}
	for i, char := range code {
		d.Src = image.NewUniform(color.RGBA{uint8(mathrand.IntN(100)), 45, uint8(60 + mathrand.IntN(100)), 255})
		d.Dot = fixed.P(6+i*38, 47+mathrand.IntN(39))
		d.DrawString(string(char))
	}
	for range 90 {
		x, y := mathrand.IntN(200), mathrand.IntN(100)
		r := mathrand.IntN(6) + 1
		for dx := -r; dx <= r; dx++ {
			for dy := -r; dy <= r; dy++ {
				if dist := dx*dx + dy*dy; dist <= r*r && dist >= (r-1)*(r-1) {
					img.SetRGBA(x+dx, y+dy, color.RGBA{145, 137, 170, 255})
				}
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}
