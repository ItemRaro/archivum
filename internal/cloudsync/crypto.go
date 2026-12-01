// Package cloudsync is the archivum-cloudsync client: key derivation and
// end-to-end encryption (docs/protocol.md of archivum-cloudsync), the HTTP
// API and the local session file.
//
// The server never sees the password, the data key or backup contents in
// clear. The password derives an auth key (sent to sign in) and a KEK that
// never leaves this machine; the account's random data key is stored on
// the server only wrapped with the KEK and with the recovery key.
package cloudsync

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"

	"golang.org/x/crypto/argon2"
)

// KDF holds the argon2id parameters of an account (from /prelogin).
type KDF struct {
	Alg     string `json:"alg"`
	Salt    []byte `json:"salt"`
	Time    uint32 `json:"time"`
	MemKiB  uint32 `json:"mem_kib"`
	Threads uint8  `json:"threads"`
}

// Client-side bounds: a malicious server must not make us burn hours of CPU
// or gigabytes of RAM, nor talk us into weak parameters at sign-up.
const (
	minTime, maxTime     = 3, 20
	minMemKiB, maxMemKiB = 64 * 1024, 1024 * 1024
	maxThreads           = 16
	keyLen               = 32
)

// NewKDF returns fresh parameters for a sign-up (random 16-byte salt).
func NewKDF() (KDF, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return KDF{}, err
	}
	return KDF{Alg: "argon2id", Salt: salt, Time: 3, MemKiB: 64 * 1024, Threads: 4}, nil
}

// Check refuses parameters outside the client's bounds.
func (k KDF) Check() error {
	switch {
	case k.Alg != "argon2id":
		return fmt.Errorf("unsupported key derivation %q", k.Alg)
	case len(k.Salt) < 16 || len(k.Salt) > 64:
		return errors.New("key derivation salt has a bad size")
	case k.Time < minTime || k.Time > maxTime, k.MemKiB < minMemKiB || k.MemKiB > maxMemKiB,
		k.Threads < 1 || k.Threads > maxThreads:
		return fmt.Errorf("key derivation parameters out of range (time %d, memory %d KiB, threads %d)", k.Time, k.MemKiB, k.Threads)
	}
	return nil
}

// Keys derived from the password.
type Keys struct {
	Auth []byte // sent to the server to sign in
	KEK  []byte // wraps the data key; never leaves this machine
}

func derive(secret []byte, info string) ([]byte, error) {
	return hkdf.Key(sha256.New, secret, nil, info, keyLen)
}

// DeriveKeys runs argon2id over the password and splits the result.
func DeriveKeys(password string, k KDF) (Keys, error) {
	if err := k.Check(); err != nil {
		return Keys{}, err
	}
	if password == "" {
		return Keys{}, errors.New("empty password")
	}
	master := argon2.IDKey([]byte(password), k.Salt, k.Time, k.MemKiB, k.Threads, keyLen)
	auth, err := derive(master, "archivum auth v1")
	if err != nil {
		return Keys{}, err
	}
	kek, err := derive(master, "archivum kek v1")
	if err != nil {
		return Keys{}, err
	}
	return Keys{Auth: auth, KEK: kek}, nil
}

// RecoveryKeys derives the auth key and KEK of a recovery secret.
func RecoveryKeys(recovery []byte) (Keys, error) {
	if len(recovery) != keyLen {
		return Keys{}, errors.New("recovery key has a bad size")
	}
	auth, err := derive(recovery, "archivum recovery auth v1")
	if err != nil {
		return Keys{}, err
	}
	kek, err := derive(recovery, "archivum recovery kek v1")
	if err != nil {
		return Keys{}, err
	}
	return Keys{Auth: auth, KEK: kek}, nil
}

const (
	aadDataKey = "archivum data key v1"
	aadFileKey = "archivum file key v1"
	aadChunk   = "archivum chunk v1"
	wrappedLen = 12 + keyLen + 16 // nonce + secret + tag = 60
)

func gcm(key []byte) (cipher.AEAD, error) {
	if len(key) != keyLen {
		return nil, errors.New("key has a bad size")
	}
	b, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(b)
}

// Wrap seals a 32-byte secret: nonce ‖ ciphertext ‖ tag (60 bytes).
func Wrap(key, secret []byte, aad string) ([]byte, error) {
	if len(secret) != keyLen {
		return nil, errors.New("secret has a bad size")
	}
	a, err := gcm(key)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, a.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return a.Seal(nonce, nonce, secret, []byte(aad)), nil
}

// ErrDecrypt means a wrong password/key or tampered data.
var ErrDecrypt = errors.New("cannot decrypt: wrong key or damaged data")

// Unwrap opens what Wrap sealed.
func Unwrap(key, wrapped []byte, aad string) ([]byte, error) {
	if len(wrapped) != wrappedLen {
		return nil, ErrDecrypt
	}
	a, err := gcm(key)
	if err != nil {
		return nil, err
	}
	out, err := a.Open(nil, wrapped[:12], wrapped[12:], []byte(aad))
	if err != nil {
		return nil, ErrDecrypt
	}
	return out, nil
}

// WrapDataKey / UnwrapDataKey use the data-key AAD.
func WrapDataKey(kek, dataKey []byte) ([]byte, error) { return Wrap(kek, dataKey, aadDataKey) }

// UnwrapDataKey opens a wrapped data key (password KEK or recovery KEK).
func UnwrapDataKey(kek, wrapped []byte) ([]byte, error) { return Unwrap(kek, wrapped, aadDataKey) }

// NewSecret returns 32 random bytes (data key, file key, recovery secret).
func NewSecret() ([]byte, error) {
	b := make([]byte, keyLen)
	_, err := rand.Read(b)
	return b, err
}

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// FormatRecovery shows a recovery secret as base32 in groups of 4
// ("ABCD-EFGH-..."), 52 letters for 32 bytes.
func FormatRecovery(secret []byte) string {
	s := b32.EncodeToString(secret)
	var parts []string
	for len(s) > 4 {
		parts = append(parts, s[:4])
		s = s[4:]
	}
	return strings.Join(append(parts, s), "-")
}

// ParseRecovery accepts what FormatRecovery printed, ignoring case, spaces
// and dashes.
func ParseRecovery(s string) ([]byte, error) {
	clean := strings.Map(func(r rune) rune {
		switch {
		case r == '-' || r == ' ' || r == '\t' || r == '\n' || r == '\r':
			return -1
		case r >= 'a' && r <= 'z':
			return r - 'a' + 'A'
		}
		return r
	}, s)
	b, err := b32.DecodeString(clean)
	if err != nil || len(b) != keyLen {
		return nil, errors.New("not a valid recovery key")
	}
	return b, nil
}

// ---- backup envelope ------------------------------------------------------

// Magic starts every envelope (the server checks it).
const Magic = "ARCVENC1"

const (
	chunkSize = 64 * 1024
	headerLen = len(Magic) + wrappedLen + 8
)

func chunkNonce(base []byte, i uint32) []byte {
	n := make([]byte, 12)
	copy(n, base)
	binary.BigEndian.PutUint32(n[8:], i)
	return n
}

func chunkAAD(final bool) []byte {
	if final {
		return append([]byte(aadChunk), 1)
	}
	return append([]byte(aadChunk), 0)
}

// Seal encrypts plaintext from r into w with a fresh file key.
func Seal(w io.Writer, r io.Reader, dataKey []byte) error {
	fileKey, err := NewSecret()
	if err != nil {
		return err
	}
	wrapped, err := Wrap(dataKey, fileKey, aadFileKey)
	if err != nil {
		return err
	}
	base := make([]byte, 8)
	if _, err := rand.Read(base); err != nil {
		return err
	}
	a, err := gcm(fileKey)
	if err != nil {
		return err
	}
	if _, err := w.Write(append(append([]byte(Magic), wrapped...), base...)); err != nil {
		return err
	}
	// Read one chunk ahead so the last one is known when it is sealed.
	cur := make([]byte, chunkSize)
	next := make([]byte, chunkSize)
	n, err := io.ReadFull(r, cur)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return err
	}
	for i := uint32(0); ; i++ {
		if i == ^uint32(0) {
			return errors.New("backup too large to encrypt")
		}
		m := 0
		if n == chunkSize {
			m, err = io.ReadFull(r, next)
			if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
				return err
			}
		}
		final := n < chunkSize || m == 0
		if _, err := w.Write(a.Seal(nil, chunkNonce(base, i), cur[:n], chunkAAD(final))); err != nil {
			return err
		}
		if final {
			return nil
		}
		cur, next, n = next, cur, m
	}
}

// Open decrypts an envelope from r into w. Nothing is trusted until each
// chunk authenticates; a truncated, reordered or extended envelope fails.
// Callers must write to a temp file and only use it when Open returns nil.
func Open(w io.Writer, r io.Reader, dataKey []byte) error {
	hdr := make([]byte, headerLen)
	if _, err := io.ReadFull(r, hdr); err != nil {
		return ErrDecrypt
	}
	if string(hdr[:len(Magic)]) != Magic {
		return errors.New("not an archivum encrypted backup")
	}
	fileKey, err := Unwrap(dataKey, hdr[len(Magic):len(Magic)+wrappedLen], aadFileKey)
	if err != nil {
		return err
	}
	base := hdr[len(Magic)+wrappedLen:]
	a, err := gcm(fileKey)
	if err != nil {
		return err
	}
	sealed := chunkSize + a.Overhead()
	cur := make([]byte, sealed)
	next := make([]byte, sealed)
	n, err := io.ReadFull(r, cur)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return ErrDecrypt
	}
	for i := uint32(0); ; i++ {
		if i == ^uint32(0) {
			return ErrDecrypt
		}
		m := 0
		if n == sealed {
			m, err = io.ReadFull(r, next)
			if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
				return err
			}
		}
		final := m == 0
		plain, err := a.Open(nil, chunkNonce(base, i), cur[:n], chunkAAD(final))
		if err != nil {
			return ErrDecrypt
		}
		if _, err := w.Write(plain); err != nil {
			return err
		}
		if final {
			return nil
		}
		cur, next, n = next, cur, m
	}
}
