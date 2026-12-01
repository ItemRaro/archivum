package peicon

import (
	"bytes"
	"encoding/binary"
	"math/rand"
	"os"
	"testing"
)

// node is a resource tree node: kids for a directory, data for a leaf.
type node struct {
	id   uint32
	kids []node
	data []byte
}

// build lays out a .rsrc section the way the linker does (directories,
// data entries, data), at virtual address va.
func build(root []node, va uint32) []byte {
	var buf []byte
	put32 := func(at int, v uint32) { binary.LittleEndian.PutUint32(buf[at:], v) }
	var dir func([]node) int
	dir = func(nodes []node) int {
		off := len(buf)
		buf = append(buf, make([]byte, 16+8*len(nodes))...)
		binary.LittleEndian.PutUint16(buf[off+14:], uint16(len(nodes)))
		for i, n := range nodes {
			at := off + 16 + 8*i
			if n.kids != nil {
				sub := dir(n.kids)
				put32(at, n.id)
				put32(at+4, uint32(sub)|1<<31)
				continue
			}
			de := len(buf)
			buf = append(buf, make([]byte, 16)...)
			d := len(buf)
			buf = append(buf, n.data...)
			for len(buf)%4 != 0 {
				buf = append(buf, 0)
			}
			put32(de, va+uint32(d))
			put32(de+4, uint32(len(n.data)))
			put32(at, n.id)
			put32(at+4, uint32(de))
		}
		return off
	}
	dir(root)
	return buf
}

func group(entries ...[4]uint16) []byte { // w, bitcount, size, id
	g := make([]byte, 6+14*len(entries))
	binary.LittleEndian.PutUint16(g[2:], 1)
	binary.LittleEndian.PutUint16(g[4:], uint16(len(entries)))
	for i, e := range entries {
		x := g[6+14*i:]
		x[0], x[1] = byte(e[0]), byte(e[0])
		binary.LittleEndian.PutUint16(x[4:], 1)
		binary.LittleEndian.PutUint16(x[6:], e[1])
		binary.LittleEndian.PutUint32(x[8:], uint32(e[2]))
		binary.LittleEndian.PutUint16(x[12:], e[3])
	}
	return g
}

func tree(groupData []byte, icons map[uint32][]byte) []node {
	var iconNodes []node
	for _, id := range []uint32{1, 2, 3} {
		if d, ok := icons[id]; ok {
			iconNodes = append(iconNodes, node{id: id, kids: []node{{id: 1033, data: d}}})
		}
	}
	return []node{
		{id: rtIcon, kids: iconNodes},
		{id: rtGroupIcon, kids: []node{{id: 1, kids: []node{{id: 1033, data: groupData}}}}},
	}
}

func TestPNGLargestWins(t *testing.T) {
	small := []byte("BMPDATA-32")
	big := append(append([]byte{}, pngMagic...), []byte("big-png")...)
	const va = 0x5000
	rsrc := build(tree(group([4]uint16{32, 32, 10, 1}, [4]uint16{0, 32, 15, 2}), map[uint32][]byte{1: small, 2: big}), va)
	data, mime, err := FromResources(rsrc, va)
	if err != nil || mime != "image/png" || !bytes.Equal(data, big) {
		t.Fatalf("got %q %q %v", data, mime, err)
	}
}

func TestBMPBecomesICO(t *testing.T) {
	bmp := []byte("BMPDATA-48x48")
	const va = 0x1000
	rsrc := build(tree(group([4]uint16{16, 8, 4, 1}, [4]uint16{48, 32, 13, 3}), map[uint32][]byte{1: []byte("tiny"), 3: bmp}), va)
	data, mime, err := FromResources(rsrc, va)
	if err != nil || mime != "image/x-icon" {
		t.Fatalf("mime %q err %v", mime, err)
	}
	if binary.LittleEndian.Uint16(data[2:]) != 1 || binary.LittleEndian.Uint16(data[4:]) != 1 || data[6] != 48 ||
		binary.LittleEndian.Uint32(data[14:]) != uint32(len(bmp)) || binary.LittleEndian.Uint32(data[18:]) != 22 ||
		!bytes.Equal(data[22:], bmp) {
		t.Fatalf("bad ico % x", data)
	}
}

func TestBrokenResources(t *testing.T) {
	const va = 0x1000
	good := build(tree(group([4]uint16{32, 32, 4, 1}), map[uint32][]byte{1: []byte("icon")}), va)
	cases := map[string][]byte{
		"empty":      nil,
		"truncated":  good[:20],
		"no icons":   build([]node{{id: 16, kids: []node{{id: 1, kids: []node{{id: 0, data: []byte("v")}}}}}}, va),
		"missing id": build(tree(group([4]uint16{32, 32, 4, 9}), map[uint32][]byte{1: []byte("icon")}), va),
	}
	// data entries pointing outside the section
	bad := append([]byte{}, good...)
	for i := 0; i+4 <= len(bad); i += 4 {
		if v := binary.LittleEndian.Uint32(bad[i:]); v >= va && v < va+uint32(len(good)) {
			binary.LittleEndian.PutUint32(bad[i:], va+1<<20)
		}
	}
	cases["data out of range"] = bad
	// a directory that points at itself must stop, not loop
	loop := append([]byte{}, good...)
	binary.LittleEndian.PutUint32(loop[16+4:], 0|1<<31)
	cases["self loop"] = loop
	// huge size
	huge := append([]byte{}, good...)
	for i := 0; i+8 <= len(huge); i += 4 {
		if binary.LittleEndian.Uint32(huge[i:]) == 4 && binary.LittleEndian.Uint32(huge[i-4:]) >= va {
			binary.LittleEndian.PutUint32(huge[i:], 1<<30)
		}
	}
	cases["huge size"] = huge
	for name, b := range cases {
		if _, _, err := FromResources(b, va); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, _, err := FromResources(good, va); err != nil {
		t.Fatalf("good: %v", err)
	}
}

func TestRandomBytesNeverPanic(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	good := build(tree(group([4]uint16{32, 32, 4, 1}), map[uint32][]byte{1: []byte("icon")}), 0x1000)
	for i := 0; i < 20000; i++ {
		b := append([]byte{}, good...)
		for j := 0; j < 1+r.Intn(4); j++ {
			b[r.Intn(len(b))] = byte(r.Intn(256))
		}
		_, _, _ = FromResources(b, 0x1000)
	}
}

func TestIconNotPE(t *testing.T) {
	if _, _, err := Icon("peicon_test.go"); err == nil {
		t.Fatal("no error for a non-PE file")
	}
}

// TestIconRealPE reads a real exe given in PEICON_EXE (e.g. a MinGW build
// with an icon resource, or a game's Wow.exe copy).
func TestIconRealPE(t *testing.T) {
	exe := os.Getenv("PEICON_EXE")
	if exe == "" {
		t.Skip("PEICON_EXE not set")
	}
	data, mime, err := Icon(exe)
	if err != nil || len(data) < 22 {
		t.Fatalf("Icon(%s): %d bytes, %v", exe, len(data), err)
	}
	t.Logf("%s: %s, %d bytes", exe, mime, len(data))
	if out := os.Getenv("PEICON_OUT"); out != "" {
		if err := os.WriteFile(out, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
