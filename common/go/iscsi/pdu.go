// Package iscsi implements a small, dependency-free iSCSI target (RFC 7143)
// sufficient for PXE/iPXE SAN boot and for exposing a diskless session as a
// block device through native OS iSCSI initiators.
//
// Supported: Login (no auth or CHAP/MD5), Text (SendTargets), Logout, NOP,
// SCSI Command/Response with READ/WRITE(6/10/12/16), INQUIRY, READ CAPACITY(10/16),
// REPORT LUNS, MODE SENSE/SELECT, SYNCHRONIZE CACHE and a few housekeeping
// commands. Digests and error recovery (ERL > 0) are not negotiated.
package iscsi

import (
	"encoding/binary"
	"errors"
	"io"
	"strings"
)

// iSCSI opcodes (RFC 7143 section 10.2.1).
const (
	OpNOPOut      = 0x00
	OpSCSICommand = 0x01
	OpTaskMgmt    = 0x02
	OpLoginReq    = 0x03
	OpTextReq     = 0x04
	OpDataOut     = 0x05
	OpLogoutReq   = 0x06
	OpNOPIn       = 0x20
	OpSCSIResp    = 0x21
	OpTaskMgmtRsp = 0x22
	OpLoginResp   = 0x23
	OpTextResp    = 0x24
	OpDataIn      = 0x25
	OpLogoutResp  = 0x26
	OpR2T         = 0x31
)

// SCSI status codes (SAM).
const (
	StatusGood           = 0x00
	StatusCheckCondition = 0x02
)

const (
	bhsLen      = 48
	maxPDUSize  = 64 << 20
	reservedTag = 0xffffffff
)

type kv struct {
	k string
	v string
}

type pdu struct {
	bhs  [bhsLen]byte
	data []byte
}

func getUint32(b []byte, off int) uint32 {
	return binary.BigEndian.Uint32(b[off : off+4])
}

func putUint32(b []byte, off int, v uint32) {
	binary.BigEndian.PutUint32(b[off:off+4], v)
}

func getUint16(b []byte, off int) uint16 {
	return binary.BigEndian.Uint16(b[off : off+2])
}

func putUint16(b []byte, off int, v uint16) {
	binary.BigEndian.PutUint16(b[off:off+2], v)
}

func appendUint32(b []byte, v uint32) []byte {
	return append(b, byte(v>>24), byte(v>>16), byte(v>>8), byte(v))
}

func appendUint16(b []byte, v uint16) []byte {
	return append(b, byte(v>>8), byte(v))
}

// readPDU reads one iSCSI PDU (BHS + optional AHS + data segment + padding).
func readPDU(r io.Reader) (*pdu, error) {
	p := &pdu{}
	if _, err := io.ReadFull(r, p.bhs[:]); err != nil {
		return nil, err
	}
	ahsLen := int(p.bhs[4]) * 4
	if ahsLen > 0 {
		if _, err := io.CopyN(io.Discard, r, int64(ahsLen)); err != nil {
			return nil, err
		}
	}
	dsl := int(p.bhs[5])<<16 | int(p.bhs[6])<<8 | int(p.bhs[7])
	if dsl > maxPDUSize {
		return nil, errors.New("iSCSI PDU data segment too large")
	}
	if dsl > 0 {
		p.data = make([]byte, dsl)
		if _, err := io.ReadFull(r, p.data); err != nil {
			return nil, err
		}
	}
	if pad := (4 - dsl%4) % 4; pad > 0 {
		if _, err := io.CopyN(io.Discard, r, int64(pad)); err != nil {
			return nil, err
		}
	}
	return p, nil
}

func writePDU(w io.Writer, bhs *[bhsLen]byte, data []byte) error {
	bhs[4] = 0
	n := len(data)
	bhs[5] = byte(n >> 16)
	bhs[6] = byte(n >> 8)
	bhs[7] = byte(n)
	pad := (4 - n%4) % 4
	buf := make([]byte, bhsLen+n+pad)
	copy(buf, bhs[:])
	copy(buf[bhsLen:], data)
	_, err := w.Write(buf)
	return err
}

// parseKeyValues parses an iSCSI text data segment. Keys are lower-cased for
// case-insensitive lookup per RFC 7143 section 5.1.
func parseKeyValues(data []byte) map[string]string {
	out := map[string]string{}
	for _, part := range strings.Split(string(data), "\x00") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		i := strings.IndexByte(part, '=')
		if i <= 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(part[:i]))
		val := strings.TrimSpace(part[i+1:])
		out[key] = val
	}
	return out
}

func encodeKeyValues(kvs []kv) []byte {
	if len(kvs) == 0 {
		return nil
	}
	var b []byte
	for _, pair := range kvs {
		b = append(b, pair.k...)
		b = append(b, '=')
		b = append(b, pair.v...)
		b = append(b, 0)
	}
	return b
}

func csvHas(list, want string) bool {
	for _, item := range strings.Split(list, ",") {
		if strings.EqualFold(strings.TrimSpace(item), want) {
			return true
		}
	}
	return false
}

func isLUNZero(lun []byte) bool {
	for _, b := range lun {
		if b != 0 {
			return false
		}
	}
	return true
}
