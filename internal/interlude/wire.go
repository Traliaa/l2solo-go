// Package interlude implements CT0 login and game channels.
// Adapted from the supplied L2J Mobius sources. See NOTICE.
package interlude

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"encoding/binary"
	"errors"
	"io"
	"net/netip"

	"filippo.io/bigmod"
	"golang.org/x/crypto/blowfish" //nolint:staticcheck // CT0 requires Blowfish on the wire.
	"l2solo/internal/storage"
)

type blockCipher = *blowfish.Cipher

func legacyCipher(key []byte) (blockCipher, error) { return blowfish.NewCipher(key) }

var (
	le        = binary.LittleEndian
	errPacket = errors.New("invalid login packet")
	initKey   = [16]byte{0x6b, 0x60, 0xcb, 0x5b, 0x82, 0xce, 0x90, 0xb1, 0xcc, 0x2b, 0x6c, 0x55, 0x6c, 0x6c, 0x6c, 0x6c}
)

// LoginEncryption uses little-endian 32-bit words within each Blowfish block.
func transform(b []byte, block func([]byte, []byte)) {
	for len(b) >= 8 {
		var tmp [8]byte
		for i := range 8 {
			tmp[i] = b[i^3]
		}
		block(tmp[:], tmp[:])
		for i := range 8 {
			b[i] = tmp[i^3]
		}
		b = b[8:]
	}
}

func checksum(b []byte) uint32 {
	var v uint32
	for len(b) >= 4 {
		v ^= le.Uint32(b)
		b = b[4:]
	}
	return v
}

func readPacket(r io.Reader, c *blowfish.Cipher) ([]byte, error) {
	var header [2]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return nil, err
	}
	n := int(le.Uint16(header[:])) - 2
	if n < 8 || n > 512 || n%8 != 0 {
		return nil, errPacket
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(r, b); err != nil {
		return nil, err
	}
	transform(b, c.Decrypt)
	if checksum(b) != 0 {
		return nil, errPacket
	}
	return b[:n-4], nil
}

func send(w io.Writer, c *blowfish.Cipher, payload []byte, initial bool) error {
	// Preserve the extra full block even when the header is already aligned.
	size := len(payload) + 4
	if initial {
		size += 4
	}
	size += 8 - size%8 + 8
	frame := make([]byte, 2+size)
	le.PutUint16(frame, uint16(len(frame)))
	b := frame[2:]
	copy(b, payload)
	if initial {
		var seed [4]byte
		rand.Read(seed[:])
		key := le.Uint32(seed[:])
		for i := 4; i < size-8; i += 4 {
			word := le.Uint32(b[i:])
			key += word
			le.PutUint32(b[i:], word^key)
		}
		le.PutUint32(b[size-8:], key)
	} else {
		le.PutUint32(b[size-4:], checksum(b[:size-4]))
	}
	transform(b, c.Encrypt)
	n, err := w.Write(frame)
	if err == nil && n != len(frame) {
		return io.ErrShortWrite
	}
	return err
}

type serverKey struct {
	modulus  *bigmod.Modulus
	exponent [128]byte
	public   [128]byte
}

func generateKey() (*serverKey, error) {
	pair, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		return nil, err
	}
	k := new(serverKey)
	pair.N.FillBytes(k.public[:])
	pair.D.FillBytes(k.exponent[:])
	k.modulus, err = bigmod.NewModulus(k.public[:])
	if err != nil {
		return nil, err
	}
	m := k.public[:]
	for i := range 4 {
		m[i], m[77+i] = m[77+i], m[i]
	}
	for i := range 64 {
		m[i] ^= m[i+64]
	}
	for i := range 4 {
		m[13+i] ^= m[52+i]
	}
	for i := range 64 {
		m[i+64] ^= m[i]
	}
	return k, nil
}

func (k *serverKey) initPacket(id uint32, key [16]byte) []byte {
	b := le.AppendUint32([]byte{0}, id)
	b = le.AppendUint32(b, 0xc621)
	b = append(b, k.public[:]...)
	for _, v := range []uint32{0x29dd954e, 0x77c39cfc, 0x97adb620, 0x07bde0f7} {
		b = le.AppendUint32(b, v)
	}
	b = append(b, key[:]...)
	return append(b, 0)
}

// RequestAuthLogin.readImpl accepts either one or two fixed-size blocks.
// Any remaining bytes belong to the transport or login metadata.
func (k *serverKey) credentials(b []byte) (string, []byte, error) {
	if len(b) < 129 || b[0] != 0 {
		return "", nil, errPacket
	}
	first, err := k.openBlock(b[1:129])
	if err != nil {
		return "", nil, err
	}
	defer clear(first)
	trim := func(field []byte) []byte { return bytes.TrimFunc(field, func(r rune) bool { return r <= 32 }) }
	if len(b) < 257 {
		return string(trim(first[0x5e:0x6c])), bytes.Clone(trim(first[0x6c:0x7c])), nil
	}
	second, err := k.openBlock(b[129:257])
	if err != nil {
		return "", nil, err
	}
	defer clear(second)
	user := string(trim(first[0x4e:])) + string(trim(second[0x4e:0x5c]))
	return user, bytes.Clone(trim(second[0x5c:0x6c])), nil
}

// Use the same fixed-width operation and public verification for both blocks.
func (k *serverKey) openBlock(block []byte) ([]byte, error) {
	input, err := bigmod.NewNat().SetBytes(block, k.modulus)
	if err != nil {
		return nil, errPacket
	}
	plain := bigmod.NewNat().Exp(input, k.exponent[:], k.modulus)
	if bigmod.NewNat().Exp(plain, []byte{1, 0, 1}, k.modulus).Equal(input) != 1 {
		return nil, errPacket
	}
	return plain.Bytes(k.modulus), nil
}

func serverList(rows []storage.InterludeServersRow) ([]byte, error) {
	return encodeList(rows, nil)
}

func encodeList(rows []storage.InterludeServersRow, routes map[int32]*route) ([]byte, error) {
	live := make(map[int32]bool)
	for _, row := range rows {
		if g := routes[row.ID]; g != nil && g.row == row {
			live[row.ID] = true
		}
	}
	return EncodeDirectory(rows, live)
}

func EncodeDirectory(rows []storage.InterludeServersRow, live map[int32]bool) ([]byte, error) {
	if len(rows) > 255 {
		return nil, errPacket
	}
	b := []byte{4, byte(len(rows)), 0}
	if len(rows) > 0 {
		b[2] = byte(rows[0].ID)
	}
	preferred := false
	for _, row := range rows {
		ip, err := netip.ParseAddr(row.Address)
		if err != nil || !ip.Is4() || row.ID < 1 || row.ID > 255 || row.Port < 1 || row.Port > 65535 {
			return nil, errPacket
		}
		b = append(b, byte(row.ID))
		b = append(b, ip.AsSlice()...)
		b = le.AppendUint32(b, uint32(row.Port))

		status := make([]byte, 12)
		if live[row.ID] {
			le.PutUint16(status[4:], 100)
			status[6] = 1
			if !preferred {
				b[2] = byte(row.ID)
				preferred = true
			}
		}
		b = append(b, status...)
	}
	return append(b, 0, 0, 0), nil
}
