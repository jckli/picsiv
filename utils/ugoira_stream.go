package utils

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image"
	"io"
	"net/http"
)

func downloadUgoira(meta *HibiApiUgoiraResponse, url string) (*bytes.Buffer, error) {
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("archive HTTP %d", resp.StatusCode)
	}
	return streamUgoira(meta, resp.Body)
}

func streamUgoira(meta *HibiApiUgoiraResponse, body io.Reader) (*bytes.Buffer, error) {
	n := len(meta.Frames)
	if n == 0 || n > 65535 {
		return nil, fmt.Errorf("invalid Ugoira frame count")
	}
	seen := make(map[string]bool, n)
	for _, frame := range meta.Frames {
		if frame.File == "" || seen[frame.File] {
			return nil, zip.ErrFormat
		}
		seen[frame.File] = true
		if frame.Delay < 0 || frame.Delay/10 > 65535 {
			return nil, fmt.Errorf("invalid frame delay")
		}
	}
	// Keep one bounded copy for central-directory validation and unusual ZIP layouts.
	var archive bytes.Buffer
	input := io.TeeReader(io.LimitReader(body, maxResponseSize+1), &archive)
	frames := make([]chan []byte, n)
	for i := range frames {
		frames[i] = make(chan []byte, 1)
	}
	var out *bytes.Buffer
	var renderErr error
	done := make(chan struct{})
	go func() {
		defer close(done)
		out, renderErr = renderGIF(meta, func(i int, bounds image.Rectangle) (image.Image, error) {
			data := <-frames[i]
			if data == nil {
				return nil, zip.ErrFormat
			}
			return decodeJPEG(data, bounds)
		})
	}()
	// Pixiv normally stores ordered JPEGs with lengths in the local headers.
	type entry struct {
		offset int64
		size   uint64
		crc    uint32
	}
	entries := make([]entry, 0, n)
	for i, frame := range meta.Frames {
		data, ok := storedJPEG(input, &archive, frame.File)
		if !ok {
			break
		}
		frames[i] <- data
		entries = append(entries, entry{int64(archive.Len() - len(data)), uint64(len(data)), crc32.ChecksumIEEE(data)})
	}
	for _, ch := range frames[len(entries):] {
		close(ch)
	}
	_, err := io.Copy(io.Discard, input)
	<-done
	if err != nil {
		return nil, err
	}
	if archive.Len() > maxResponseSize {
		return nil, fmt.Errorf("Ugoira archive too large")
	}
	if len(entries) != n {
		return encodeUgoira(meta, archive.Bytes())
	}
	if renderErr != nil {
		return nil, renderErr
	}
	z, err := zip.NewReader(bytes.NewReader(archive.Bytes()), int64(archive.Len()))
	if err != nil {
		return nil, err
	}
	if len(z.File) != n {
		return nil, zip.ErrFormat
	}
	for i, f := range z.File {
		if f.Name != meta.Frames[i].File || f.Method != zip.Store {
			return encodeUgoira(meta, archive.Bytes())
		}
		offset, err := f.DataOffset()
		e := entries[i]
		if err != nil || offset != e.offset || f.UncompressedSize64 != e.size || f.CompressedSize64 != e.size || f.CRC32 != e.crc {
			return nil, zip.ErrFormat
		}
	}
	return out, nil
}

func storedJPEG(r io.Reader, archive *bytes.Buffer, name string) ([]byte, bool) {
	var header [30]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return nil, false
	}
	le := binary.LittleEndian
	if le.Uint32(header[:]) != 0x04034b50 || le.Uint16(header[6:])&^0x800 != 0 || le.Uint16(header[8:]) != zip.Store {
		return nil, false
	}
	size := le.Uint32(header[18:])
	if size == 0 || size > 8<<20 || size != le.Uint32(header[22:]) || int(le.Uint16(header[26:])) != len(name) {
		return nil, false
	}
	filename := make([]byte, len(name))
	if _, err := io.ReadFull(r, filename); err != nil || string(filename) != name {
		return nil, false
	}
	if _, err := io.CopyN(io.Discard, r, int64(le.Uint16(header[28:]))); err != nil {
		return nil, false
	}
	start := archive.Len()
	if _, err := io.CopyN(io.Discard, r, int64(size)); err != nil {
		return nil, false
	}
	return archive.Bytes()[start:], true
}
