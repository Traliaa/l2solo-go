package interlude

import "encoding/binary"

const maxAllyCrest = 192

// CT0 sends the prepared 8x12 texture as opaque bytes. Only an explicit
// zero length with no trailing data may remove a crest.
func parseAllyCrest(b []byte) (image []byte, oversized bool) {
	if len(b) < 5 || b[0] != 0x87 {
		return nil, false
	}
	n := int32(binary.LittleEndian.Uint32(b[1:]))
	if n > maxAllyCrest {
		return nil, true
	}
	if int(n) != len(b)-5 {
		return nil, false
	}
	return b[5:], false
}

func allyCrestPacket(id int32, image []byte) []byte {
	b := make([]byte, 9+len(image))
	b[0] = 0xae
	binary.LittleEndian.PutUint32(b[1:], uint32(id))
	binary.LittleEndian.PutUint32(b[5:], uint32(len(image)))
	copy(b[9:], image)
	return b
}
