package utils

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"hash/crc32"
	"image"
	"image/color"
	"image/color/palette"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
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
	const metadata = `{"zip_urls":{"medium":"https://i.pximg.net/img-zip-ugoira/sample.zip"},"frames":[{"file":"first.jpg","delay":20},{"file":"second.jpg","delay":60}]}`
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		switch r.URL.Path {
		case "/v1/pixiv/ugoira_metadata/42":
			io.WriteString(w, metadata)
		case "/v1/pixiv/illust/proxy/img-zip-ugoira/sample.zip":
			w.Write(data.Bytes())
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	t.Setenv("PIXIV_API_URL", server.URL)
	defer gifs.Remove("42")
	for range 2 {
		reader, err := UgoiraGIF("42")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := gif.DecodeAll(reader); err != nil {
			t.Fatal(err)
		}
	}
	if requests.Load() != 2 {
		t.Fatalf("expected one metadata request and one download, got %d", requests.Load())
	}
	var meta HibiApiUgoiraResponse
	if err := json.Unmarshal([]byte(metadata), &meta); err != nil {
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

func TestStreamStoredJPEG(t *testing.T) {
	var jpegData, archive bytes.Buffer
	if err := jpeg.Encode(&jpegData, image.NewGray(image.Rect(0, 0, 16, 16)), nil); err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(&archive)
	size := uint32(jpegData.Len())
	w, err := z.CreateRaw(&zip.FileHeader{Name: "frame.jpg", Method: zip.Store, CompressedSize64: uint64(size), UncompressedSize64: uint64(size), CRC32: crc32.ChecksumIEEE(jpegData.Bytes())})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = w.Write(jpegData.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	var meta HibiApiUgoiraResponse
	if err = json.Unmarshal([]byte(`{"frames":[{"file":"frame.jpg","delay":40}]}`), &meta); err != nil {
		t.Fatal(err)
	}
	data := archive.Bytes()
	got, err := streamUgoira(&meta, bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	want, err := encodeUgoira(&meta, data)
	if err != nil || !bytes.Equal(got.Bytes(), want.Bytes()) {
		t.Fatal("GIF changed")
	}
	if _, err := streamUgoira(&meta, bytes.NewReader(data[:len(data)-20])); err == nil {
		t.Fatal("accepted truncated archive")
	}
}
