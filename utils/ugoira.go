package utils

import (
	"archive/zip"
	"bytes"
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"io"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/andybons/gogif"
	"github.com/hashicorp/golang-lru/v2/expirable"
)

var (
	gifs = expirable.NewLRU[string, []byte](4, nil, 5*time.Minute)
	// Bound the memory used by decoded frames across simultaneous Discord requests.
	conversion sync.Mutex
	downloads  = make(chan struct{}, 2)
	pending    sync.Map
)

func UgoiraGIF(id string) (*bytes.Reader, error) {
	if data, ok := gifs.Get(id); ok {
		return bytes.NewReader(data), nil
	}
	// Share a single download and conversion, with independent readers for Discord.
	job, _ := pending.LoadOrStore(id, sync.OnceValues(func() ([]byte, error) {
		defer pending.Delete(id)
		if data, ok := gifs.Get(id); ok {
			return data, nil
		}
		return loadGIF(id)
	}))
	data, err := job.(func() ([]byte, error))()
	if err != nil {
		return nil, err
	}
	return bytes.NewReader(data), nil
}

func loadGIF(id string) ([]byte, error) {
	downloads <- struct{}{}
	defer func() { <-downloads }()
	meta, err := RequestHibiApiUgoira(id)
	if err != nil {
		return nil, err
	}
	path, ok := strings.CutPrefix(meta.ZipUrls.Medium, "https://i.pximg.net/")
	if !ok || !strings.HasPrefix(path, "img-zip-ugoira/") || strings.Contains(path, "..") {
		return nil, fmt.Errorf("invalid Ugoira archive URL")
	}
	base := strings.TrimRight(os.Getenv("PIXIV_API_URL"), "/")
	out, err := downloadUgoira(meta, base+"/v1/pixiv/illust/proxy/"+path)
	if err != nil {
		out, err = downloadUgoira(meta, "https://pximg.jackli.dev/"+path)
		if err != nil {
			return nil, err
		}
	}
	gifData := out.Bytes()
	if len(gifData) <= 4<<20 {
		if cap(gifData) > 4<<20 {
			gifData = bytes.Clone(gifData)
		}
		gifs.Add(id, gifData)
	}
	return gifData, nil
}

func encodeUgoira(meta *HibiApiUgoiraResponse, data []byte) (*bytes.Buffer, error) {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	n := len(meta.Frames)
	if n == 0 || n != len(archive.File) {
		return nil, fmt.Errorf("Ugoira frame count mismatch")
	}
	files := make(map[string]*zip.File, n)
	for _, file := range archive.File {
		files[file.Name] = file
	}
	ordered := make([]*zip.File, n)
	for i, frame := range meta.Frames {
		file := files[frame.File]
		if file == nil || frame.Delay < 0 || frame.Delay/10 > 65535 {
			return nil, fmt.Errorf("invalid Ugoira frame %d", i)
		}
		delete(files, frame.File)
		ordered[i] = file
	}
	return renderGIF(meta, func(i int, bounds image.Rectangle) (image.Image, error) {
		return decodeFrame(ordered[i], bounds)
	})
}

func renderGIF(meta *HibiApiUgoiraResponse, decode func(int, image.Rectangle) (image.Image, error)) (*bytes.Buffer, error) {
	n := len(meta.Frames)
	first, err := decode(0, image.Rectangle{})
	if err != nil {
		return nil, err
	}
	conversion.Lock()
	defer conversion.Unlock()
	bounds := first.Bounds()
	if int64(bounds.Dx())*int64(bounds.Dy())*int64(n) > 64<<20 {
		return nil, fmt.Errorf("Ugoira exceeds the pixel budget")
	}
	animation := gif.GIF{Image: make([]*image.Paletted, n), Delay: make([]int, n)}
	for i, frame := range meta.Frames {
		animation.Delay[i] = frame.Delay / 10
	}
	palette := image.NewPaletted(bounds, nil)
	quantizer := gogif.MedianCutQuantizer{NumColor: 256}
	quantizer.Quantize(palette, bounds, first, image.Point{})
	index := indexPalette(palette.Palette)
	animation.Image[0] = palette

	workers := min(runtime.GOMAXPROCS(0), 4, n)
	var group sync.WaitGroup
	var failure error
	var once sync.Once
	for worker := range workers {
		group.Add(1)
		go func() {
			defer group.Done()
			for i := worker; i < n; i += workers {
				if i == 0 {
					index.dither(palette, first)
					continue
				}
				frame, err := decode(i, bounds)
				if err != nil {
					once.Do(func() { failure = err })
					return
				}
				dst := image.NewPaletted(bounds, palette.Palette)
				index.dither(dst, frame)
				animation.Image[i] = dst
			}
		}()
	}
	group.Wait()
	if failure != nil {
		return nil, failure
	}
	out := new(bytes.Buffer)
	out.Grow(min(bounds.Dx()*bounds.Dy()*n/3, 4<<20))
	if err := gif.EncodeAll(out, &animation); err != nil {
		return nil, err
	}
	return out, nil
}

func decodeFrame(file *zip.File, bounds image.Rectangle) (image.Image, error) {
	if file.UncompressedSize64 > 8<<20 {
		return nil, fmt.Errorf("Ugoira frame too large")
	}
	reader, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	data := make([]byte, file.UncompressedSize64)
	_, err = io.ReadFull(reader, data)
	if err != nil {
		return nil, err
	}
	if _, err := reader.Read(make([]byte, 1)); err != io.EOF {
		return nil, fmt.Errorf("invalid Ugoira frame data")
	}
	return decodeJPEG(data, bounds)
}

func decodeJPEG(data []byte, bounds image.Rectangle) (image.Image, error) {
	config, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if config.Width*config.Height > 1<<20 || (!bounds.Empty() && bounds.Size() != image.Pt(config.Width, config.Height)) {
		return nil, fmt.Errorf("invalid Ugoira frame dimensions")
	}
	return jpeg.Decode(bytes.NewReader(data))
}
