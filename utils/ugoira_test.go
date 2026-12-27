package utils

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/color/palette"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"io"
	"testing"
)

func TestDitherMatchesStandardLibrary(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 256, 128))
	for y := range 128 {
		for x := range 256 {
			src.SetRGBA(x, y, color.RGBA{uint8(x), uint8(2 * y), uint8(x * y), 255})
		}
	}
	for _, colors := range []color.Palette{palette.Plan9, {color.Black, color.White}, {color.Black}} {
		got, want := image.NewPaletted(src.Bounds(), colors), image.NewPaletted(src.Bounds(), colors)
		indexPalette(colors).dither(got, src)
		draw.FloydSteinberg.Draw(want, src.Bounds(), src, image.Point{})
		if !bytes.Equal(got.Pix, want.Pix) {
			t.Fatal("pixel mismatch")
		}
	}
}

func TestUgoiraFrameOrderAndTiming(t *testing.T) {
	var data bytes.Buffer
	z := zip.NewWriter(&data)
	for _, name := range []string{"second.jpg", "first.jpg"} {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		img := image.NewGray(image.Rect(0, 0, 16, 16))
		for i := range img.Pix {
			img.Pix[i] = uint8(i)
		}
		if name == "second.jpg" {
			clear(img.Pix)
		}
		if err := jpeg.Encode(w, img, nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	var meta HibiApiUgoiraResponse
	if err := json.Unmarshal([]byte(`{"frames":[{"file":"first.jpg","delay":20},{"file":"second.jpg","delay":60}]}`), &meta); err != nil {
		t.Fatal(err)
	}
	out, err := encodeUgoira(&meta, data.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	g, err := gif.DecodeAll(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Image) != 2 || g.Delay[0] != 2 || g.Delay[1] != 6 || g.LoopCount != 0 {
		t.Fatal("unexpected timing")
	}
	first, _, _, _ := g.Image[0].At(15, 15).RGBA()
	second, _, _, _ := g.Image[1].At(15, 15).RGBA()
	if first <= second {
		t.Fatal("wrong frame order")
	}
	meta.Frames[1].File = "missing.jpg"
	if _, err := encodeUgoira(&meta, data.Bytes()); err == nil {
		t.Fatal("accepted missing frame")
	}
	if _, err := encodeUgoira(&meta, []byte("bad zip")); err == nil {
		t.Fatal("accepted invalid zip")
	}
}

func TestConcurrentGIFReaders(t *testing.T) {
	gifs.Add("test", []byte("gif"))
	t.Cleanup(func() { gifs.Remove("test") })
	for range 8 {
		t.Run("reader", func(t *testing.T) {
			t.Parallel()
			r, err := UgoiraGIF("test")
			if err != nil {
				t.Fatal(err)
			}
			data, err := io.ReadAll(r)
			if err != nil || string(data) != "gif" {
				t.Fatal("incorrect cached GIF")
			}
		})
	}
}
