package bytekiller

import (
	"encoding/binary"
	"errors"
)

// ByteKiller 1.3 decompressor for Another World resources: a bit-exact
// reverse-LZ unpacker matching the Delphine Software VM engine. Port of
// tools/bytekiller.py (from anotheresp32, MIT, by Tony M).

// Decompressor unpacks one ByteKiller stream.
type Decompressor struct {
	data   []byte
	srcPos int
	size   int
	dst    []byte
	dstPos int
	crc    uint32
	bits   uint32
	err    error
}

// New builds a decompressor for data. The stream ends with three
// big-endian words — unpacked size, crc seed, first bit word — and the
// unpacker walks backwards from the end.
func New(data []byte) (*Decompressor, error) {
	d := &Decompressor{data: data, srcPos: len(data) - 4}
	size, err := d.be32()
	if err != nil {
		return nil, err
	}
	d.size = int(size)
	d.dst = make([]byte, d.size)
	d.dstPos = d.size - 1
	d.crc, err = d.be32()
	if err != nil {
		return nil, err
	}
	d.bits, err = d.be32()
	if err != nil {
		return nil, err
	}
	d.crc ^= d.bits
	return d, nil
}

// be32 reads the big-endian word at srcPos and steps back over it,
// mirroring Python's struct.unpack('>I', data[src:src+4]); src -= 4.
func (d *Decompressor) be32() (uint32, error) {
	src := d.srcPos
	d.srcPos -= 4
	if src < 0 || src+4 > len(d.data) {
		return 0, errors.New("ByteKiller stream is truncated")
	}
	return binary.BigEndian.Uint32(d.data[src : src+4]), nil
}

func (d *Decompressor) nextBit() bool {
	carry := d.bits&1 != 0
	d.bits >>= 1
	if d.bits == 0 {
		v, err := d.be32()
		if err != nil {
			d.err = err
			d.bits = 1 << 31
			return carry
		}
		d.bits = v
		d.crc ^= v
		carry = d.bits&1 != 0
		d.bits = (1 << 31) | (d.bits >> 1)
	}
	return carry
}

func (d *Decompressor) getBits(count int) int {
	bits := 0
	for i := 0; i < count; i++ {
		bits <<= 1
		if d.nextBit() {
			bits |= 1
		}
	}
	return bits
}

func (d *Decompressor) copyLiteral(bitsCount, length int) {
	count := d.getBits(bitsCount) + length + 1
	d.size -= count
	if d.size < 0 {
		count += d.size
		d.size = 0
	}
	for i := 0; i < count; i++ {
		d.dst[d.dstPos-i] = byte(d.getBits(8))
	}
	d.dstPos -= count
}

func (d *Decompressor) copyReference(bitsCount, count int) {
	d.size -= count
	if d.size < 0 {
		count += d.size
		d.size = 0
	}
	offset := d.getBits(bitsCount)
	for i := 0; i < count; i++ {
		d.dst[d.dstPos-i] = d.dst[d.dstPos-i+offset]
	}
	d.dstPos -= count
}

// Run decodes the stream, returning the unpacked bytes and whether the
// stream's CRC checked out.
func (d *Decompressor) Run() ([]byte, bool, error) {
	for d.size > 0 {
		if !d.nextBit() {
			if !d.nextBit() {
				d.copyLiteral(3, 0)
			} else {
				d.copyReference(8, 2)
			}
		} else {
			code := d.getBits(2)
			switch code {
			case 3:
				d.copyLiteral(8, 8)
			case 2:
				count := d.getBits(8) + 1
				d.copyReference(12, count)
			case 1:
				d.copyReference(10, 4)
			case 0:
				d.copyReference(9, 3)
			}
		}
	}
	return d.dst, d.crc == 0, d.err
}

// Decompress unpacks a ByteKiller 1.3 stream, failing on a CRC mismatch.
func Decompress(data []byte) ([]byte, error) {
	dec, err := New(data)
	if err != nil {
		return nil, err
	}
	out, crcOK, err := dec.Run()
	if err != nil {
		return nil, err
	}
	if !crcOK {
		return nil, errors.New("ByteKiller decompression CRC mismatch!")
	}
	return out, nil
}
