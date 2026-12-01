// Package peicon extracts the main icon of a Windows executable (PE), so
// the window can show the game's own logo instead of bundled art.
//
// Only the resource section is read, with bounds checks on every offset;
// a broken or hostile exe gives an error, never a panic or a huge read.
package peicon

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	rtIcon      = 3
	rtGroupIcon = 14
	maxSection  = 64 << 20 // resource section read limit
	maxImage    = 4 << 20  // single icon image limit
)

var pngMagic = []byte("\x89PNG\r\n\x1a\n")

// Icon returns the largest image of the exe's first icon group. mime is
// "image/png" when the image is a PNG (usual for 256 px icons) and
// "image/x-icon" otherwise; data is then a complete .ico file.
func Icon(exe string) (data []byte, mime string, err error) {
	f, err := pe.Open(exe)
	if err != nil {
		return nil, "", err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	s := f.Section(".rsrc")
	if s == nil {
		return nil, "", errors.New("no resources")
	}
	if s.Size > maxSection {
		return nil, "", fmt.Errorf("resource section too large (%d bytes)", s.Size)
	}
	raw, err := s.Data()
	if err != nil {
		return nil, "", err
	}
	return FromResources(raw, s.VirtualAddress)
}

// FromResources does the work of Icon on a raw .rsrc section loaded at
// virtual address va.
func FromResources(rsrc []byte, va uint32) ([]byte, string, error) {
	r := res{b: rsrc, va: va}
	group, err := r.first(rtGroupIcon)
	if err != nil {
		return nil, "", fmt.Errorf("icon group: %w", err)
	}
	if len(group) < 6 {
		return nil, "", errors.New("icon group too short")
	}
	count := int(binary.LittleEndian.Uint16(group[4:]))
	best, bestScore := -1, -1
	for i := 0; i < count; i++ {
		e := group[6+14*i:]
		if len(e) < 14 {
			break
		}
		w := int(e[0])
		if w == 0 {
			w = 256
		}
		score := w*100 + int(binary.LittleEndian.Uint16(e[6:]))
		if score > bestScore {
			best, bestScore = i, score
		}
	}
	if best < 0 {
		return nil, "", errors.New("empty icon group")
	}
	e := group[6+14*best:]
	id := uint32(binary.LittleEndian.Uint16(e[12:]))
	img, err := r.byID(rtIcon, id)
	if err != nil {
		return nil, "", fmt.Errorf("icon %d: %w", id, err)
	}
	if bytes.HasPrefix(img, pngMagic) {
		return img, "image/png", nil
	}
	// Build a one-image .ico: ICONDIR + ICONDIRENTRY + the BMP data.
	ico := make([]byte, 22, 22+len(img))
	binary.LittleEndian.PutUint16(ico[2:], 1) // type icon
	binary.LittleEndian.PutUint16(ico[4:], 1) // one image
	copy(ico[6:14], e[:8])                    // w, h, colors, reserved, planes, bit count
	binary.LittleEndian.PutUint32(ico[14:], uint32(len(img)))
	binary.LittleEndian.PutUint32(ico[18:], 22)
	return append(ico, img...), "image/x-icon", nil
}

// res walks the PE resource tree: type -> name/id -> language -> data.
type res struct {
	b  []byte
	va uint32
}

type entry struct {
	id     uint32
	named  bool
	subdir bool
	off    uint32
}

func (r res) entries(off uint32) ([]entry, error) {
	if uint64(off)+16 > uint64(len(r.b)) {
		return nil, errors.New("directory out of range")
	}
	d := r.b[off:]
	n := int(binary.LittleEndian.Uint16(d[12:])) + int(binary.LittleEndian.Uint16(d[14:]))
	if uint64(off)+16+uint64(n)*8 > uint64(len(r.b)) {
		return nil, errors.New("directory entries out of range")
	}
	out := make([]entry, 0, n)
	for i := 0; i < n; i++ {
		x := d[16+8*i:]
		name, ptr := binary.LittleEndian.Uint32(x), binary.LittleEndian.Uint32(x[4:])
		out = append(out, entry{id: name &^ (1 << 31), named: name&(1<<31) != 0,
			subdir: ptr&(1<<31) != 0, off: ptr &^ (1 << 31)})
	}
	return out, nil
}

// leaf follows the first entry down to a data entry and returns its bytes.
func (r res) leaf(e entry) ([]byte, error) {
	for depth := 0; e.subdir; depth++ {
		if depth > 2 {
			return nil, errors.New("resource tree too deep")
		}
		sub, err := r.entries(e.off)
		if err != nil {
			return nil, err
		}
		if len(sub) == 0 {
			return nil, errors.New("empty resource directory")
		}
		e = sub[0]
	}
	if uint64(e.off)+16 > uint64(len(r.b)) {
		return nil, errors.New("data entry out of range")
	}
	rva, size := binary.LittleEndian.Uint32(r.b[e.off:]), binary.LittleEndian.Uint32(r.b[e.off+4:])
	if size > maxImage {
		return nil, fmt.Errorf("resource too large (%d bytes)", size)
	}
	if rva < r.va || uint64(rva-r.va)+uint64(size) > uint64(len(r.b)) {
		return nil, errors.New("resource data out of range")
	}
	start := rva - r.va
	return r.b[start : start+size], nil
}

func (r res) typeDir(typ uint32) (entry, error) {
	top, err := r.entries(0)
	if err != nil {
		return entry{}, err
	}
	for _, e := range top {
		if !e.named && e.id == typ && e.subdir {
			return e, nil
		}
	}
	return entry{}, errors.New("not found")
}

// first returns the first resource of a type (any name, any language).
func (r res) first(typ uint32) ([]byte, error) {
	t, err := r.typeDir(typ)
	if err != nil {
		return nil, err
	}
	return r.leaf(t)
}

// byID returns the resource of a type with a numeric id (any language).
func (r res) byID(typ, id uint32) ([]byte, error) {
	t, err := r.typeDir(typ)
	if err != nil {
		return nil, err
	}
	names, err := r.entries(t.off)
	if err != nil {
		return nil, err
	}
	for _, e := range names {
		if !e.named && e.id == id {
			return r.leaf(e)
		}
	}
	return nil, errors.New("not found")
}
