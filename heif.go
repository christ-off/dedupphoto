package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/gen2brain/heic"
)

const (
	// appMemory is the part of the memory cap kept for everything but decoding.
	appMemory = 100 << 20
	// bytesPerPixel is what decoding a HEIC needs at its peak (docs/adr/0002).
	bytesPerPixel = 34
	// maxHeaderBox bounds how much of a file is read to find its dimensions.
	maxHeaderBox = 1 << 20
)

// ErrTooLarge reports a HEIC that can't be decoded within the memory cap.
var ErrTooLarge = errors.New("photo is too large for the memory cap")

// checkSize returns ErrTooLarge for a HEIF file with more pixels than the memory
// cap allows. Other formats pass. Only the ftyp and meta boxes are read.
func checkSize(file io.ReaderAt, memoryCap int64) error {
	var start [8]byte
	if _, err := file.ReadAt(start[:], 0); err != nil || string(start[4:]) != "ftyp" {
		return nil // not a HEIF file, the decoder reports what is wrong with it
	}
	header, err := headerBoxes(file)
	if err != nil {
		return err
	}
	cfg, err := heic.DecodeConfig(bytes.NewReader(header))
	if err != nil {
		return err
	}
	if int64(cfg.Width)*int64(cfg.Height) > (memoryCap-appMemory)/bytesPerPixel {
		return fmt.Errorf("%w: %dx%d pixels", ErrTooLarge, cfg.Width, cfg.Height)
	}
	return nil
}

// headerBoxes returns the ftyp box followed by the meta box. The decoder only
// looks for meta near the start of a file, but Samsung writes it after the
// image data (mdat), which is skipped here without being read.
func headerBoxes(file io.ReaderAt) ([]byte, error) {
	boxes := map[string][]byte{}
	var offset int64
	for boxes["ftyp"] == nil || boxes["meta"] == nil {
		kind, size, err := boxAt(file, offset)
		if err != nil {
			return nil, fmt.Errorf("fail to find the meta box: %w", err)
		}
		if kind == "ftyp" || kind == "meta" {
			if boxes[kind], err = readBox(file, offset, size); err != nil {
				return nil, fmt.Errorf("fail to read the %s box: %w", kind, err)
			}
		}
		offset += size
	}
	return append(boxes["ftyp"], boxes["meta"]...), nil
}

// readBox reads a whole ftyp or meta box.
func readBox(file io.ReaderAt, offset, size int64) ([]byte, error) {
	if size > maxHeaderBox {
		return nil, fmt.Errorf("%d bytes is too big", size)
	}
	box := make([]byte, size)
	_, err := file.ReadAt(box, offset)
	return box, err
}

// boxAt reads the type and size of the box starting at offset.
func boxAt(file io.ReaderAt, offset int64) (kind string, size int64, err error) {
	var header [16]byte
	if _, err := file.ReadAt(header[:8], offset); err != nil {
		return "", 0, err
	}
	size = int64(binary.BigEndian.Uint32(header[:4]))
	headerSize := int64(8)
	if size == 1 { // the size follows the type, on 64 bits
		if _, err := file.ReadAt(header[8:], offset+8); err != nil {
			return "", 0, err
		}
		size = int64(binary.BigEndian.Uint64(header[8:]))
		headerSize = 16
	}
	if size < headerSize {
		return "", 0, fmt.Errorf("bad box size %d", size)
	}
	return string(header[4:8]), size, nil
}
