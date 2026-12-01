package cloudsync

import (
	"bytes"
	"crypto/rand"
	"errors"
	"strings"
	"testing"
)

func secret(t *testing.T) []byte {
	t.Helper()
	b, err := NewSecret()
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestDeriveKeys(t *testing.T) {
	k, err := NewKDF()
	if err != nil {
		t.Fatal(err)
	}
	a, err := DeriveKeys("correct horse", k)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := DeriveKeys("correct horse", k)
	c, _ := DeriveKeys("correct horsE", k)
	if !bytes.Equal(a.Auth, b.Auth) || !bytes.Equal(a.KEK, b.KEK) {
		t.Fatal("not deterministic")
	}
	if bytes.Equal(a.Auth, a.KEK) || bytes.Equal(a.Auth, c.Auth) || len(a.Auth) != 32 {
		t.Fatal("keys not independent")
	}
	if _, err := DeriveKeys("", k); err == nil {
		t.Fatal("empty password accepted")
	}
	// A server must not talk the client into weak or absurd parameters.
	for _, bad := range []KDF{
		{Alg: "scrypt", Salt: k.Salt, Time: 3, MemKiB: 65536, Threads: 4},
		{Alg: "argon2id", Salt: k.Salt[:8], Time: 3, MemKiB: 65536, Threads: 4},
		{Alg: "argon2id", Salt: k.Salt, Time: 1, MemKiB: 65536, Threads: 4},
		{Alg: "argon2id", Salt: k.Salt, Time: 3, MemKiB: 1024, Threads: 4},
		{Alg: "argon2id", Salt: k.Salt, Time: 3, MemKiB: 64 << 20, Threads: 4},
		{Alg: "argon2id", Salt: k.Salt, Time: 1000, MemKiB: 65536, Threads: 4},
		{Alg: "argon2id", Salt: k.Salt, Time: 3, MemKiB: 65536, Threads: 0},
	} {
		if _, err := DeriveKeys("pw", bad); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

func TestWrapAndRecovery(t *testing.T) {
	data, kek := secret(t), secret(t)
	w, err := WrapDataKey(kek, data)
	if err != nil || len(w) != 60 {
		t.Fatal(len(w), err)
	}
	got, err := UnwrapDataKey(kek, w)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatal("unwrap", err)
	}
	if _, err := UnwrapDataKey(secret(t), w); !errors.Is(err, ErrDecrypt) {
		t.Fatal("wrong key opened")
	}
	if _, err := Unwrap(kek, w, aadFileKey); !errors.Is(err, ErrDecrypt) {
		t.Fatal("other purpose (AAD) opened")
	}
	w[20] ^= 1
	if _, err := UnwrapDataKey(kek, w); !errors.Is(err, ErrDecrypt) {
		t.Fatal("tampered opened")
	}

	rec := secret(t)
	s := FormatRecovery(rec)
	if len(strings.ReplaceAll(s, "-", "")) != 52 || strings.Count(s, "-") != 12 {
		t.Fatal(s)
	}
	back, err := ParseRecovery(" " + strings.ToLower(strings.ReplaceAll(s, "-", " ")) + "\n")
	if err != nil || !bytes.Equal(back, rec) {
		t.Fatal("parse", err)
	}
	for _, bad := range []string{"", "abc", s[:len(s)-2], s + "AAAA", strings.Replace(s, s[:1], "1", 1)} {
		if _, err := ParseRecovery(bad); err == nil {
			t.Errorf("ParseRecovery(%q) accepted", bad)
		}
	}
	rk, err := RecoveryKeys(rec)
	if err != nil || bytes.Equal(rk.Auth, rk.KEK) {
		t.Fatal(err)
	}
}

func TestEnvelope(t *testing.T) {
	key := secret(t)
	for _, size := range []int{0, 1, chunkSize - 1, chunkSize, chunkSize + 1, 3 * chunkSize, 3*chunkSize + 77} {
		plain := make([]byte, size)
		if _, err := rand.Read(plain); err != nil {
			t.Fatal(err)
		}
		var env bytes.Buffer
		if err := Seal(&env, bytes.NewReader(plain), key); err != nil {
			t.Fatal(err)
		}
		chunks := max(1, (size+chunkSize-1)/chunkSize)
		if size > 0 && size%chunkSize == 0 {
			chunks = size / chunkSize
		}
		if want := headerLen + size + chunks*16; env.Len() != want {
			t.Fatalf("size %d: envelope %d bytes, want %d", size, env.Len(), want)
		}
		if !bytes.HasPrefix(env.Bytes(), []byte(Magic)) {
			t.Fatal("no magic")
		}
		var out bytes.Buffer
		if err := Open(&out, bytes.NewReader(env.Bytes()), key); err != nil || !bytes.Equal(out.Bytes(), plain) {
			t.Fatalf("size %d: round trip failed: %v", size, err)
		}
		e := env.Bytes()
		bad := map[string][]byte{
			"wrong key": nil,
			"flipped":   flip(e, len(e)-1),
			"header":    flip(e, 10),
			"appended":  append(append([]byte{}, e...), e[headerLen:]...),
			"cut short": e[:len(e)-1],
		}
		if chunks > 1 {
			// Drop the whole last chunk: the one before is not marked final.
			last := (size - (chunks-1)*chunkSize) + 16
			bad["dropped last chunk"] = e[:len(e)-last]
		}
		if chunks > 2 {
			// Swap the first two (full) chunks.
			sw := append([]byte{}, e...)
			c := chunkSize + 16
			copy(sw[headerLen:], e[headerLen+c:headerLen+2*c])
			copy(sw[headerLen+c:], e[headerLen:headerLen+c])
			bad["reordered"] = sw
		}
		for name, b := range bad {
			k := key
			if b == nil {
				b, k = e, secret(t)
			}
			if err := Open(&bytes.Buffer{}, bytes.NewReader(b), k); err == nil {
				t.Errorf("size %d, %s: opened", size, name)
			}
		}
	}
	if err := Open(&bytes.Buffer{}, strings.NewReader("NOTMAGIC"+strings.Repeat("x", 100)), key); err == nil {
		t.Fatal("bad magic opened")
	}
}

func flip(b []byte, i int) []byte {
	c := append([]byte{}, b...)
	c[i] ^= 0x80
	return c
}
