// Package iscsitest provides a minimal iSCSI initiator used by tests and
// diagnostics to drive the target in netbar-common/iscsi.
package iscsitest

import (
	"crypto/md5"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

const (
	bhsLen      = 48
	reservedTag = 0xffffffff
	opSCSICommand = 0x01
	opLoginReq    = 0x03
	opTextReq     = 0x04
	opDataOut     = 0x05
	opLogoutReq   = 0x06
	opNOPOut      = 0x00
	opNOPIn       = 0x20
	opSCSIResp    = 0x21
	opLoginResp   = 0x23
	opTextResp    = 0x24
	opDataIn      = 0x25
	opLogoutResp  = 0x26
	opR2T         = 0x31
	statusGood           = 0x00
	statusCheckCondition = 0x02
)

// Options configures a test initiator session.
type Options struct {
	InitiatorName string
	TargetName    string
	CHAPUser      string
	CHAPSecret    string
	Discovery     bool
	Timeout       time.Duration
}

// Client is a minimal iSCSI initiator session over one TCP connection.
type Client struct {
	conn       net.Conn
	itt        uint32
	statSN     uint32
	expCmdSN   uint32
	tsih       uint16
	peerMaxDSL int
	loginKeys  map[string]string
}

type kv struct {
	k string
	v string
}

func encodeKV(kvs []kv) []byte {
	var b []byte
	for _, p := range kvs {
		b = append(b, p.k...)
		b = append(b, '=')
		b = append(b, p.v...)
		b = append(b, 0)
	}
	return b
}

func parseKV(data []byte) map[string]string {
	out := map[string]string{}
	for _, part := range strings.Split(string(data), "\x00") {
		part = strings.TrimSpace(part)
		i := strings.IndexByte(part, '=')
		if i <= 0 {
			continue
		}
		out[strings.ToLower(strings.TrimSpace(part[:i]))] = strings.TrimSpace(part[i+1:])
	}
	return out
}

func getU32(b []byte, off int) uint32 { return binary.BigEndian.Uint32(b[off : off+4]) }
func putU32(b []byte, off int, v uint32) {
	binary.BigEndian.PutUint32(b[off:off+4], v)
}
func putU16(b []byte, off int, v uint16) {
	binary.BigEndian.PutUint16(b[off:off+2], v)
}

func decodeBinary(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") {
		if b, err := hex.DecodeString(s[2:]); err == nil {
			return b, nil
		}
	}
	if b, err := hex.DecodeString(s); err == nil {
		return b, nil
	}
	if b, err := base64.StdEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return nil, errors.New("bad binary value")
}

type pdu struct {
	bhs  [bhsLen]byte
	data []byte
}

func readPDU(r net.Conn) (*pdu, error) {
	p := &pdu{}
	if _, err := readFull(r, p.bhs[:]); err != nil {
		return nil, err
	}
	ahs := int(p.bhs[4]) * 4
	if ahs > 0 {
		if _, err := readFull(r, make([]byte, ahs)); err != nil {
			return nil, err
		}
	}
	dsl := int(p.bhs[5])<<16 | int(p.bhs[6])<<8 | int(p.bhs[7])
	if dsl > 64<<20 {
		return nil, errors.New("PDU too large")
	}
	if dsl > 0 {
		p.data = make([]byte, dsl)
		if _, err := readFull(r, p.data); err != nil {
			return nil, err
		}
	}
	if pad := (4 - dsl%4) % 4; pad > 0 {
		if _, err := readFull(r, make([]byte, pad)); err != nil {
			return nil, err
		}
	}
	return p, nil
}

func readFull(r net.Conn, b []byte) (int, error) {
	n := 0
	for n < len(b) {
		m, err := r.Read(b[n:])
		n += m
		if err != nil {
			return n, err
		}
	}
	return n, nil
}

func writePDU(w net.Conn, bhs *[bhsLen]byte, data []byte) error {
	n := len(data)
	bhs[4] = 0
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

// Dial connects and completes login. A rejected login returns an error
// describing the status class/detail.
func Dial(addr string, opt Options) (*Client, error) {
	if opt.InitiatorName == "" {
		opt.InitiatorName = "iqn.2024-01.netbar:test-initiator"
	}
	timeout := opt.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return nil, err
	}
	if err := conn.SetDeadline(time.Now().Add(timeout)); err != nil {
		_ = conn.Close()
		return nil, err
	}
	c := &Client{conn: conn, peerMaxDSL: 262144, loginKeys: map[string]string{}}
	if err := c.login(opt); err != nil {
		_ = conn.Close()
		return nil, err
	}
	_ = conn.SetDeadline(time.Time{})
	return c, nil
}

func (c *Client) login(opt Options) error {
	sessionType := "Normal"
	if opt.Discovery {
		sessionType = "Discovery"
	}
	reqKeys := []kv{
		{"InitiatorName", opt.InitiatorName},
		{"SessionType", sessionType},
		{"AuthMethod", "CHAP,None"},
		{"CHAP_A", "5"},
		{"HeaderDigest", "None"},
		{"DataDigest", "None"},
		{"MaxRecvDataSegmentLength", "262144"},
		{"MaxBurstLength", "262144"},
		{"FirstBurstLength", "65536"},
		{"ImmediateData", "Yes"},
		{"InitialR2T", "Yes"},
		{"MaxOutstandingR2T", "1"},
		{"DataPDUInOrder", "Yes"},
		{"DataSequenceInOrder", "Yes"},
		{"ErrorRecoveryLevel", "0"},
		{"DefaultTime2Wait", "2"},
		{"DefaultTime2Retain", "20"},
		{"MaxConnections", "1"},
	}
	if opt.TargetName != "" {
		reqKeys = append(reqKeys, kv{"TargetName", opt.TargetName})
	}
	csg, nsg, T := byte(0), byte(1), false
	for step := 0; step < 8; step++ {
		flags, class, detail, tsih, respKeys, err := c.loginExchange(csg, nsg, T, reqKeys)
		if err != nil {
			return err
		}
		for k, v := range respKeys {
			c.loginKeys[k] = v
		}
		if class != 0 {
			return fmt.Errorf("login rejected: class=0x%02x detail=0x%02x", class, detail)
		}
		_, hasI := respKeys["chap_i"]
		_, hasC := respKeys["chap_c"]
		if hasI && hasC {
			if opt.CHAPSecret == "" {
				return errors.New("target requires CHAP authentication")
			}
			iVal, _ := strconv.Atoi(respKeys["chap_i"])
			challenge, err := decodeBinary(respKeys["chap_c"])
			if err != nil {
				return fmt.Errorf("bad CHAP_C: %w", err)
			}
			h := md5.New()
			_, _ = h.Write([]byte{byte(iVal)})
			_, _ = h.Write([]byte(opt.CHAPSecret))
			_, _ = h.Write(challenge)
			resp := h.Sum(nil)
			reqKeys = []kv{
				{"CHAP_N", opt.CHAPUser},
				{"CHAP_R", "0x" + hex.EncodeToString(resp)},
			}
			csg, nsg, T = 0, 1, false
			continue
		}
		rT := flags&0x80 != 0
		rcsg := (flags >> 2) & 0x03
		rnsg := flags & 0x03
		if rT && rnsg == 3 {
			c.tsih = tsih
			return nil
		}
		if rT && rcsg == 0 && rnsg == 1 {
			csg, nsg, T = 1, 3, true
			reqKeys = nil
			continue
		}
		if !rT && rcsg == 0 && rnsg == 1 {
			csg, nsg, T = 1, 3, true
			reqKeys = nil
			continue
		}
		if rT && rcsg == 1 {
			csg, nsg, T = 1, 3, true
			reqKeys = nil
			continue
		}
		return fmt.Errorf("unexpected login response flags 0x%02x", flags)
	}
	return errors.New("login did not complete")
}

func (c *Client) loginExchange(csg, nsg byte, T bool, keys []kv) (flags, class, detail byte, tsih uint16, respKeys map[string]string, err error) {
	c.itt++
	var b [bhsLen]byte
	b[0] = opLoginReq
	b[1] = (csg & 0x03) << 2
	b[1] |= nsg & 0x03
	if T {
		b[1] |= 0x80
	}
	copy(b[8:14], "TEST01")
	putU16(b[:], 14, 0)
	putU32(b[:], 16, c.itt)
	putU16(b[:], 20, 1)
	putU32(b[:], 24, c.expCmdSN)
	putU32(b[:], 28, c.statSN)
	if err := writePDU(c.conn, &b, encodeKV(keys)); err != nil {
		return 0, 0, 0, 0, nil, err
	}
	resp, err := readPDU(c.conn)
	if err != nil {
		return 0, 0, 0, 0, nil, err
	}
	if resp.bhs[0]&0x3f != opLoginResp {
		return 0, 0, 0, 0, nil, fmt.Errorf("expected Login Response, got opcode 0x%02x", resp.bhs[0]&0x3f)
	}
	c.statSN = getU32(resp.bhs[:], 24)
	c.expCmdSN = getU32(resp.bhs[:], 28)
	return resp.bhs[1], resp.bhs[36], resp.bhs[37], binary.BigEndian.Uint16(resp.bhs[14:16]), parseKV(resp.data), nil
}

// LoginKeys returns the negotiated login key/value pairs.
func (c *Client) LoginKeys() map[string]string {
	out := make(map[string]string, len(c.loginKeys))
	for k, v := range c.loginKeys {
		out[k] = v
	}
	return out
}

// TSIH returns the target-assigned session handle.
func (c *Client) TSIH() uint16 { return c.tsih }

// Text sends a Text Request and returns the response keys.
func (c *Client) Text(keys map[string]string) (map[string]string, error) {
	c.itt++
	var kvs []kv
	for k, v := range keys {
		kvs = append(kvs, kv{k, v})
	}
	var b [bhsLen]byte
	b[0] = opTextReq
	b[1] = 0x80
	putU32(b[:], 16, c.itt)
	putU32(b[:], 24, c.expCmdSN)
	putU32(b[:], 28, c.statSN)
	if err := writePDU(c.conn, &b, encodeKV(kvs)); err != nil {
		return nil, err
	}
	resp, err := readPDU(c.conn)
	if err != nil {
		return nil, err
	}
	if resp.bhs[0]&0x3f != opTextResp {
		return nil, fmt.Errorf("expected Text Response, got opcode 0x%02x", resp.bhs[0]&0x3f)
	}
	c.statSN = getU32(resp.bhs[:], 24)
	c.expCmdSN = getU32(resp.bhs[:], 28)
	return parseKV(resp.data), nil
}

// NOP exchanges ping data with a NOP-Out/NOP-In pair.
func (c *Client) NOP(data []byte) ([]byte, error) {
	c.itt++
	var b [bhsLen]byte
	b[0] = opNOPOut
	b[1] = 0x80
	putU32(b[:], 16, c.itt)
	putU32(b[:], 20, reservedTag)
	putU32(b[:], 24, c.expCmdSN)
	putU32(b[:], 28, c.statSN)
	if err := writePDU(c.conn, &b, data); err != nil {
		return nil, err
	}
	resp, err := readPDU(c.conn)
	if err != nil {
		return nil, err
	}
	if resp.bhs[0]&0x3f != opNOPIn {
		return nil, fmt.Errorf("expected NOP-In, got opcode 0x%02x", resp.bhs[0]&0x3f)
	}
	if getU32(resp.bhs[:], 16) != c.itt {
		return nil, errors.New("NOP-In ITT mismatch")
	}
	c.statSN = getU32(resp.bhs[:], 24)
	return resp.data, nil
}

// Logout terminates the session.
func (c *Client) Logout() error {
	c.itt++
	var b [bhsLen]byte
	b[0] = opLogoutReq
	b[1] = 0x80
	putU32(b[:], 16, c.itt)
	putU32(b[:], 24, c.expCmdSN)
	putU32(b[:], 28, c.statSN)
	if err := writePDU(c.conn, &b, nil); err != nil {
		return err
	}
	resp, err := readPDU(c.conn)
	if err != nil {
		return err
	}
	if resp.bhs[0]&0x3f != opLogoutResp {
		return fmt.Errorf("expected Logout Response, got opcode 0x%02x", resp.bhs[0]&0x3f)
	}
	return nil
}

// Close closes the underlying TCP connection.
func (c *Client) Close() error { return c.conn.Close() }

// RawSCSI sends a SCSI command. writeData is sent either as immediate data
// (immediate=true) or through R2T solicitation (immediate=false).
func (c *Client) RawSCSI(cdb []byte, expected uint32, writeData []byte, immediate bool) (data []byte, status byte, sense []byte, err error) {
	if len(cdb) > 16 {
		return nil, 0, nil, errors.New("CDB too long")
	}
	if len(cdb) < 16 {
		c2 := make([]byte, 16)
		copy(c2, cdb)
		cdb = c2
	}
	c.itt++
	itt := c.itt
	var flags byte = 0x80 // F: no unsolicited data follows
	if expected > 0 && len(writeData) == 0 {
		flags |= 0x40 // R
	}
	if len(writeData) > 0 {
		flags |= 0x20 // W
	}
	var seg []byte
	if immediate && len(writeData) > 0 {
		seg = writeData
	}
	var b [bhsLen]byte
	b[0] = opSCSICommand
	b[1] = flags
	putU32(b[:], 16, itt)
	putU32(b[:], 20, expected)
	putU32(b[:], 24, c.expCmdSN)
	putU32(b[:], 28, c.statSN)
	copy(b[32:48], cdb)
	if err := writePDU(c.conn, &b, seg); err != nil {
		return nil, 0, nil, err
	}
	dataOffsets := map[uint32][]byte{}
	var dataSN uint32
	var out []byte
	for {
		resp, err := readPDU(c.conn)
		if err != nil {
			return nil, 0, nil, err
		}
		switch resp.bhs[0] & 0x3f {
		case opDataIn:
			off := getU32(resp.bhs[:], 40)
			dataOffsets[off] = append([]byte(nil), resp.data...)
			max := uint32(0)
			for o, d := range dataOffsets {
				if o+uint32(len(d)) > max {
					max = o + uint32(len(d))
				}
			}
			out = make([]byte, max)
			for o, d := range dataOffsets {
				copy(out[o:], d)
			}
			if resp.bhs[1]&0x80 != 0 && resp.bhs[1]&0x01 != 0 {
				// status carried in Data-In
				status = resp.bhs[3]
				var sns []byte
				if len(resp.data) >= 2 && status == statusCheckCondition {
					_ = resp.data
				}
				if len(out) >= int(expected) && expected > 0 {
					out = out[:expected]
				}
				return out, status, sns, nil
			}
		case opR2T:
			ttt := getU32(resp.bhs[:], 20)
			roff := getU32(resp.bhs[:], 40)
			rlen := getU32(resp.bhs[:], 44)
			if uint64(roff)+uint64(rlen) > uint64(len(writeData)) {
				return nil, 0, nil, fmt.Errorf("R2T requests data beyond write buffer (%d+%d > %d)", roff, rlen, len(writeData))
			}
			chunk := writeData[roff : roff+rlen]
			step := c.peerMaxDSL
			if step <= 0 || step > 65536 {
				step = 65536
			}
			for pos := 0; pos < len(chunk); pos += step {
				end := pos + step
				if end > len(chunk) {
					end = len(chunk)
				}
				var db [bhsLen]byte
				db[0] = opDataOut
				if end == len(chunk) {
					db[1] = 0x80
				}
				putU32(db[:], 16, itt)
				putU32(db[:], 20, ttt)
				putU32(db[:], 28, c.statSN)
				putU32(db[:], 36, dataSN)
				putU32(db[:], 40, roff+uint32(pos))
				dataSN++
				if err := writePDU(c.conn, &db, chunk[pos:end]); err != nil {
					return nil, 0, nil, err
				}
			}
		case opSCSIResp:
			status = resp.bhs[3]
			c.statSN = getU32(resp.bhs[:], 24)
			c.expCmdSN = getU32(resp.bhs[:], 28)
			if status == statusCheckCondition && len(resp.data) >= 2 {
				slen := int(binary.BigEndian.Uint16(resp.data[0:2]))
				if slen > 0 && 2+slen <= len(resp.data) {
					sense = append([]byte(nil), resp.data[2:2+slen]...)
				}
			}
			if expected > 0 && uint32(len(out)) > expected {
				out = out[:expected]
			}
			return out, status, sense, nil
		case opNOPIn:
			continue
		default:
			return nil, 0, nil, fmt.Errorf("unexpected opcode 0x%02x while waiting for response", resp.bhs[0]&0x3f)
		}
	}
}

// Inquiry sends a standard INQUIRY.
func (c *Client) Inquiry() ([]byte, error) {
	cdb := []byte{0x12, 0x00, 0x00, 0x00, 36, 0x00}
	data, status, sns, err := c.RawSCSI(cdb, 36, nil, false)
	if err != nil {
		return nil, err
	}
	if status != statusGood {
		return nil, fmt.Errorf("INQUIRY status=0x%02x sense=%x", status, sns)
	}
	return data, nil
}

// ReadCapacity10 returns last LBA and block size.
func (c *Client) ReadCapacity10() (uint32, uint32, error) {
	cdb := []byte{0x25, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	data, status, sns, err := c.RawSCSI(cdb, 8, nil, false)
	if err != nil {
		return 0, 0, err
	}
	if status != statusGood || len(data) < 8 {
		return 0, 0, fmt.Errorf("READ CAPACITY status=0x%02x sense=%x", status, sns)
	}
	return getU32(data, 0), getU32(data, 4), nil
}

// ReadCapacity16 returns last LBA (64-bit) and block size.
func (c *Client) ReadCapacity16() (uint64, uint32, error) {
	cdb := []byte{0x9E, 0x10, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	data, status, sns, err := c.RawSCSI(cdb, 32, nil, false)
	if err != nil {
		return 0, 0, err
	}
	if status != statusGood || len(data) < 12 {
		return 0, 0, fmt.Errorf("READ CAPACITY(16) status=0x%02x sense=%x", status, sns)
	}
	return binary.BigEndian.Uint64(data[0:8]), getU32(data, 8), nil
}

// Read10 reads blocks using READ(10).
func (c *Client) Read10(lba uint32, blocks uint16) ([]byte, error) {
	cdb := make([]byte, 10)
	cdb[0] = 0x28
	binary.BigEndian.PutUint32(cdb[2:6], lba)
	binary.BigEndian.PutUint16(cdb[7:9], blocks)
	data, status, sns, err := c.RawSCSI(cdb, uint32(blocks)*512, nil, false)
	if err != nil {
		return nil, err
	}
	if status != statusGood {
		return nil, fmt.Errorf("READ(10) status=0x%02x sense=%x", status, sns)
	}
	return data, nil
}

// Write10 writes data using WRITE(10), soliciting via R2T when immediate is false.
func (c *Client) Write10(lba uint32, data []byte, immediate bool) error {
	if len(data)%512 != 0 {
		return errors.New("write data must be 512-byte aligned")
	}
	cdb := make([]byte, 10)
	cdb[0] = 0x2A
	binary.BigEndian.PutUint32(cdb[2:6], lba)
	binary.BigEndian.PutUint16(cdb[7:9], uint16(len(data)/512))
	_, status, sns, err := c.RawSCSI(cdb, uint32(len(data)), data, immediate)
	if err != nil {
		return err
	}
	if status != statusGood {
		return fmt.Errorf("WRITE(10) status=0x%02x sense=%x", status, sns)
	}
	return nil
}

// SyncCache sends SYNCHRONIZE CACHE(10).
func (c *Client) SyncCache() error {
	cdb := []byte{0x35, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	_, status, sns, err := c.RawSCSI(cdb, 0, nil, false)
	if err != nil {
		return err
	}
	if status != statusGood {
		return fmt.Errorf("SYNCHRONIZE CACHE status=0x%02x sense=%x", status, sns)
	}
	return nil
}
