package iscsi

import (
	"encoding/binary"
	"fmt"
)

const sectorSize = 512

// sense returns a fixed-format (0x70) 18-byte sense buffer.
func sense(key, asc, ascq byte) []byte {
	s := make([]byte, 18)
	s[0] = 0x70
	s[2] = key
	s[7] = 10 // additional length
	s[12] = asc
	s[13] = ascq
	return s
}

func checkCondition(key, asc, ascq byte) ([]byte, byte, []byte) {
	return nil, StatusCheckCondition, sense(key, asc, ascq)
}

func cdbBlocks(cdb []byte) (lba uint64, blocks uint64, ok bool) {
	switch cdb[0] {
	case 0x08, 0x0A: // READ/WRITE(6)
		lba = uint64(cdb[1]&0x1f)<<16 | uint64(cdb[2])<<8 | uint64(cdb[3])
		blocks = uint64(cdb[4])
		if blocks == 0 {
			blocks = 256
		}
		return lba, blocks, true
	case 0x28, 0x2A: // READ/WRITE(10)
		lba = uint64(binary.BigEndian.Uint32(cdb[2:6]))
		blocks = uint64(binary.BigEndian.Uint16(cdb[7:9]))
		return lba, blocks, true
	case 0xA8, 0xAA: // READ/WRITE(12)
		lba = uint64(binary.BigEndian.Uint32(cdb[2:6]))
		blocks = uint64(binary.BigEndian.Uint32(cdb[6:10]))
		return lba, blocks, true
	case 0x88, 0x8A: // READ/WRITE(16)
		lba = binary.BigEndian.Uint64(cdb[2:10])
		blocks = uint64(binary.BigEndian.Uint32(cdb[10:14]))
		return lba, blocks, true
	}
	return 0, 0, false
}

func inquiryData(cdb []byte, size int64) ([]byte, byte, []byte) {
	evpd := cdb[1]&0x01 != 0
	page := cdb[2]
	alloc := int(binary.BigEndian.Uint16(cdb[3:5]))
	var data []byte
	if !evpd {
		b := make([]byte, 36)
		b[0] = 0x00 // direct access block device
		b[1] = 0x00 // not removable
		b[2] = 0x05 // SPC-3
		b[3] = 0x02 // response data format
		b[4] = 31   // additional length
		b[7] = 0x02 // command queueing supported
		copy(b[8:16], "NETBAR  ")
		copy(b[16:32], "DISKLESS DISK   ")
		copy(b[32:36], "0.2.0")
		data = b
	} else {
		switch page {
		case 0x00:
			data = []byte{0x00, 0x00, 0x00, 0x02, 0x00, 0x80}
		case 0x80:
			serial := fmt.Sprintf("NETBAR-DISKLESS-%X", uint64(size))
			b := make([]byte, 4+len(serial))
			b[1] = 0x80
			binary.BigEndian.PutUint16(b[2:4], uint16(len(serial)))
			copy(b[4:], serial)
			data = b
		default:
			return checkCondition(0x05, 0x24, 0x00)
		}
	}
	if alloc > 0 && alloc < len(data) {
		data = data[:alloc]
	}
	return data, StatusGood, nil
}

func modeSenseData(cdb []byte, ten bool) ([]byte, byte, []byte) {
	pageCode := cdb[2] & 0x3f
	dbd := cdb[1]&0x08 != 0
	var pages []byte
	if pageCode == 0x08 || pageCode == 0x3f {
		p := make([]byte, 20) // caching mode page
		p[0] = 0x08
		p[1] = 18
		p[2] = 0x04 // WCE: write cache enabled
		pages = append(pages, p...)
	}
	if ten {
		out := make([]byte, 8)
		out = append(out, pages...)
		if dbd {
			// no block descriptor
		}
		binary.BigEndian.PutUint16(out[0:2], uint16(len(out)-2))
		var alloc int
		if len(cdb) >= 9 {
			alloc = int(binary.BigEndian.Uint16(cdb[7:9]))
		}
		if alloc > 0 && alloc < len(out) {
			out = out[:alloc]
		}
		return out, StatusGood, nil
	}
	out := make([]byte, 4)
	out = append(out, pages...)
	out[0] = byte(len(out) - 1)
	alloc := int(cdb[4])
	if alloc > 0 && alloc < len(out) {
		out = out[:alloc]
	}
	return out, StatusGood, nil
}

// isWriteCommand reports whether the CDB carries a data-out transfer whose
// payload must be collected before execution.
func isWriteCommand(op byte) bool {
	switch op {
	case 0x0A, 0x2A, 0xAA, 0x8A, // WRITE(6/10/12/16)
		0x15, 0x55: // MODE SELECT(6/10)
		return true
	}
	return false
}

// executeSCSI executes one SCSI CDB against backend b.
func executeSCSI(b Backend, cdb []byte, writeData []byte) (dataOut []byte, status byte, senseData []byte) {
	if len(cdb) < 6 {
		return checkCondition(0x05, 0x20, 0x00)
	}
	op := cdb[0]
	switch op {
	case 0x00: // TEST UNIT READY
		return nil, StatusGood, nil
	case 0x03: // REQUEST SENSE
		alloc := int(cdb[4])
		data := sense(0x00, 0x00, 0x00)
		if alloc > 0 && alloc < len(data) {
			data = data[:alloc]
		}
		return data, StatusGood, nil
	case 0x12: // INQUIRY
		return inquiryData(cdb, backendSize(b))
	case 0x1A: // MODE SENSE(6)
		return modeSenseData(cdb, false)
	case 0x5A: // MODE SENSE(10)
		return modeSenseData(cdb, true)
	case 0x15, 0x55: // MODE SELECT(6/10): accept and ignore
		return nil, StatusGood, nil
	case 0x1B, 0x1E: // START STOP UNIT / PREVENT ALLOW
		return nil, StatusGood, nil
	case 0x25: // READ CAPACITY(10)
		blocks := uint64(backendSize(b) / sectorSize)
		var last uint32 = 0xffffffff
		if blocks > 0 && blocks-1 <= 0xffffffff {
			last = uint32(blocks - 1)
		}
		out := make([]byte, 8)
		binary.BigEndian.PutUint32(out[0:4], last)
		binary.BigEndian.PutUint32(out[4:8], sectorSize)
		return out, StatusGood, nil
	case 0x23: // READ FORMAT CAPACITIES
		blocks := uint32(0xffffffff)
		if sz := backendSize(b); sz >= 0 && uint64(sz/sectorSize) <= 0xffffffff {
			blocks = uint32(uint64(sz) / sectorSize)
		}
		out := make([]byte, 12)
		binary.BigEndian.PutUint32(out[0:4], 8)
		binary.BigEndian.PutUint32(out[4:8], blocks)
		out[8] = 0x02 // formatted media
		return out, StatusGood, nil
	case 0x9E: // SERVICE ACTION IN(16)
		if cdb[1]&0x1f != 0x10 {
			return checkCondition(0x05, 0x20, 0x00)
		}
		blocks := uint64(backendSize(b) / sectorSize)
		var last uint64
		if blocks > 0 {
			last = blocks - 1
		}
		out := make([]byte, 32)
		binary.BigEndian.PutUint64(out[0:8], last)
		binary.BigEndian.PutUint32(out[8:12], sectorSize)
		return out, StatusGood, nil
	case 0xA0: // REPORT LUNS
		out := make([]byte, 16)
		binary.BigEndian.PutUint32(out[0:4], 8)
		if len(cdb) >= 10 {
			if alloc := int(binary.BigEndian.Uint32(cdb[6:10])); alloc > 0 && alloc < len(out) {
				out = out[:alloc]
			}
		}
		return out, StatusGood, nil
	case 0x08, 0x28, 0xA8, 0x88: // READ(6/10/12/16)
		lba, blocks, ok := cdbBlocks(cdb)
		if !ok {
			return checkCondition(0x05, 0x20, 0x00)
		}
		sz := backendSize(b)
		total := uint64(0)
		if sz > 0 {
			total = uint64(sz) / sectorSize
		}
		if blocks == 0 {
			return nil, StatusGood, nil
		}
		if lba >= total || lba+blocks > total {
			return checkCondition(0x05, 0x21, 0x00) // LBA out of range
		}
		if b == nil {
			return checkCondition(0x0B, 0x00, 0x00)
		}
		nbytes := int(blocks) * sectorSize
		buf := make([]byte, nbytes)
		n, err := b.ReadAt(buf, int64(lba)*sectorSize)
		if err != nil || n != nbytes {
			return checkCondition(0x03, 0x11, 0x00) // unrecovered read error
		}
		return buf, StatusGood, nil
	case 0x0A, 0x2A, 0xAA, 0x8A: // WRITE(6/10/12/16)
		lba, blocks, ok := cdbBlocks(cdb)
		if !ok {
			return checkCondition(0x05, 0x20, 0x00)
		}
		sz := backendSize(b)
		total := uint64(0)
		if sz > 0 {
			total = uint64(sz) / sectorSize
		}
		if blocks == 0 {
			return nil, StatusGood, nil
		}
		if lba >= total || lba+blocks > total {
			return checkCondition(0x05, 0x21, 0x00)
		}
		nbytes := int(blocks) * sectorSize
		if len(writeData) < nbytes {
			return checkCondition(0x05, 0x26, 0x00) // invalid field in parameter list
		}
		if b == nil {
			return checkCondition(0x0B, 0x00, 0x00)
		}
		n, err := b.WriteAt(writeData[:nbytes], int64(lba)*sectorSize)
		if err != nil || n != nbytes {
			return checkCondition(0x03, 0x0C, 0x00) // write error
		}
		return nil, StatusGood, nil
	case 0x2F, 0x8F: // VERIFY(10/16): no-op verification
		return nil, StatusGood, nil
	case 0x35, 0x91: // SYNCHRONIZE CACHE(10/16)
		if b != nil {
			if err := b.Sync(); err != nil {
				return checkCondition(0x03, 0x0C, 0x00)
			}
		}
		return nil, StatusGood, nil
	default:
		return checkCondition(0x05, 0x20, 0x00) // invalid command operation code
	}
}

func backendSize(b Backend) int64 {
	if b == nil {
		return 0
	}
	if sz := b.Size(); sz > 0 {
		return sz
	}
	return 0
}
