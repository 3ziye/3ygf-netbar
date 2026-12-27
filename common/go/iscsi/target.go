package iscsi

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	maxBurstLength   = 262144
	firstBurstLength = 65536
	defaultMaxRecv   = 262144
	minPeerMaxRecv   = 512
	maxPeerMaxRecv   = 16 << 20
)

// Backend is the block storage exposed through one iSCSI session (one LUN).
type Backend interface {
	Size() int64
	ReadAt(p []byte, off int64) (int, error)
	WriteAt(p []byte, off int64) (int, error)
	Sync() error
	Close() error
}

// Config configures an iSCSI target server.
type Config struct {
	// IQN is the target name that initiators connect to.
	IQN string
	// CHAPUser / CHAPSecret enable CHAP/MD5 initiator authentication when
	// CHAPSecret is non-empty. An empty CHAPUser accepts any CHAP name.
	CHAPUser   string
	CHAPSecret string
	// MaxRecvDataSegmentLength advertised to initiators (default 262144).
	MaxRecvDataSegmentLength int
	// Open is called once per initiator session after login succeeds. The
	// returned backend serves LUN 0 until the connection logs out or closes.
	Open func(initiatorName string) (Backend, error)
	// Logf optionally receives protocol/error logs.
	Logf func(format string, args ...any)
}

// Server is an iSCSI target listening on TCP (default port 3260).
type Server struct {
	cfg Config
}

// NewServer builds a target server and fills practical defaults.
func NewServer(cfg Config) *Server {
	if strings.TrimSpace(cfg.IQN) == "" {
		cfg.IQN = "iqn.2024-01.netbar:diskless"
	}
	if cfg.MaxRecvDataSegmentLength < 512 {
		cfg.MaxRecvDataSegmentLength = defaultMaxRecv
	}
	if cfg.MaxRecvDataSegmentLength > maxPeerMaxRecv {
		cfg.MaxRecvDataSegmentLength = maxPeerMaxRecv
	}
	return &Server{cfg: cfg}
}

func (s *Server) logf(format string, args ...any) {
	if s.cfg.Logf != nil {
		s.cfg.Logf(format, args...)
	} else {
		log.Printf("[iscsi] "+format, args...)
	}
}

func (s *Server) maxRecv() int { return s.cfg.MaxRecvDataSegmentLength }

// ListenAndServe listens on addr and serves until ctx is cancelled.
func (s *Server) ListenAndServe(ctx context.Context, addr string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	return s.Serve(ctx, ln)
}

// Serve accepts connections from ln until ctx is cancelled and all active
// connections have finished.
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	var wg sync.WaitGroup
	stop := context.AfterFunc(ctx, func() { _ = ln.Close() })
	defer stop()
	var serveErr error
	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				break
			}
			if ne, ok := err.(net.Error); ok && ne.Temporary() {
				time.Sleep(20 * time.Millisecond)
				continue
			}
			serveErr = err
			break
		}
		wg.Add(1)
		go func(c net.Conn) {
			defer wg.Done()
			s.ServeConn(ctx, c)
		}(conn)
	}
	wg.Wait()
	if serveErr != nil && ctx.Err() == nil {
		return serveErr
	}
	return nil
}

// ServeConn handles one iSCSI connection.
func (s *Server) ServeConn(ctx context.Context, conn net.Conn) {
	c := &connState{
		srv:        s,
		conn:       conn,
		peerMaxDSL: 8192,
		tsih:       randomNonZeroUint16(),
		ttt:        0x1000,
	}
	if tc, ok := conn.(*net.TCPConn); ok {
		_ = tc.SetKeepAlive(true)
		_ = tc.SetKeepAlivePeriod(30 * time.Second)
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	defer func() {
		if c.backend != nil {
			if err := c.backend.Close(); err != nil {
				s.logf("关闭后端失败: %v", err)
			}
		}
		_ = conn.Close()
	}()
	for !c.closing {
		p, err := readPDU(conn)
		if err != nil {
			return
		}
		if err := c.dispatch(p); err != nil {
			if !errors.Is(err, errLoginRejected) {
				s.logf("连接 %s 处理失败: %v", conn.RemoteAddr(), err)
			}
			return
		}
	}
}

var errLoginRejected = errors.New("login rejected")

type connState struct {
	srv  *Server
	conn net.Conn

	statSN   uint32
	expCmdSN uint32

	initiatorName   string
	sessionType     string
	discovery       bool
	targetRequested string
	peerMaxDSL      int

	authOK   bool
	chapSent bool
	chapI    byte
	chapC    []byte

	tsih     uint16
	loggedIn bool
	backend  Backend
	ttt      uint32
	closing  bool
}

func randomNonZeroUint16() uint16 {
	var b [2]byte
	for {
		_, _ = rand.Read(b[:])
		v := binary.BigEndian.Uint16(b[:])
		if v != 0 {
			return v
		}
	}
}

func (c *connState) nextStatSN() uint32 {
	c.statSN++
	return c.statSN
}

func (c *connState) maxCmdSN() uint32 { return c.expCmdSN + 64 }

func (c *connState) nextTTT() uint32 {
	c.ttt++
	if c.ttt == reservedTag {
		c.ttt = 0x1000
	}
	return c.ttt
}

func (c *connState) writePDU(bhs *[bhsLen]byte, data []byte) error {
	if err := writePDU(c.conn, bhs, data); err != nil {
		c.closing = true
		return err
	}
	return nil
}

func (c *connState) dispatch(p *pdu) error {
	op := p.bhs[0] & 0x3f
	immediate := p.bhs[0]&0x40 != 0
	if !immediate {
		cmdSN := getUint32(p.bhs[:], 24)
		if int32(cmdSN-c.expCmdSN) >= 0 {
			c.expCmdSN = cmdSN + 1
		}
	}
	switch op {
	case OpLoginReq:
		return c.handleLogin(p)
	case OpTextReq:
		return c.handleText(p)
	case OpSCSICommand:
		return c.handleSCSI(p)
	case OpNOPOut:
		return c.handleNOPOut(p)
	case OpLogoutReq:
		return c.handleLogout(p)
	case OpTaskMgmt:
		return c.handleTaskMgmt(p)
	case OpDataOut:
		return errors.New("unexpected SCSI Data-Out PDU")
	default:
		return fmt.Errorf("不支持的 iSCSI opcode 0x%02x", op)
	}
}

func (c *connState) rejectLogin(p *pdu, csg, nsg byte, class, detail byte) error {
	if err := c.sendLoginResponse(p, true, csg, nsg, 0, class, detail, nil); err != nil {
		return err
	}
	return errLoginRejected
}

func (c *connState) handleLogin(p *pdu) error {
	flags := p.bhs[1]
	T := flags&0x80 != 0
	csg := (flags >> 2) & 0x03
	nsg := flags & 0x03
	if p.bhs[3] > 0 {
		return c.rejectLogin(p, csg, nsg, 0x02, 0x05) // unsupported version
	}
	reqTSIH := getUint16(p.bhs[:], 14)
	keys := parseKeyValues(p.data)
	if v := keys["initiatorname"]; v != "" {
		c.initiatorName = strings.TrimSpace(v)
	}
	if v := keys["sessiontype"]; v != "" {
		c.sessionType = strings.TrimSpace(v)
		if strings.EqualFold(c.sessionType, "Discovery") {
			c.discovery = true
		}
	}
	if v := keys["targetname"]; v != "" {
		c.targetRequested = strings.TrimSpace(v)
	}
	if v := keys["maxrecvdatasegmentlength"]; v != "" {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			if n < minPeerMaxRecv {
				n = minPeerMaxRecv
			}
			if n > maxPeerMaxRecv {
				n = maxPeerMaxRecv
			}
			c.peerMaxDSL = n
		}
	}
	if c.initiatorName == "" {
		return c.rejectLogin(p, csg, nsg, 0x02, 0x07) // missing parameter
	}
	if c.targetRequested != "" && !c.discovery && !strings.EqualFold(c.targetRequested, c.srv.cfg.IQN) {
		return c.rejectLogin(p, csg, nsg, 0x02, 0x03) // target not found
	}

	replyTSIH := reqTSIH
	if c.srv.cfg.CHAPSecret != "" && !c.authOK {
		if _, hasR := keys["chap_r"]; hasR {
			if !c.chapSent || !verifyCHAP(keys["chap_n"], keys["chap_r"], c.chapI, c.chapC, c.srv.cfg.CHAPUser, c.srv.cfg.CHAPSecret) {
				return c.rejectLogin(p, csg, nsg, 0x02, 0x01) // authentication failure
			}
			c.authOK = true
			var resp []kv
			if c.targetRequested != "" {
				resp = append(resp, kv{"TargetName", c.srv.cfg.IQN})
			}
			return c.sendLoginResponse(p, true, 0, 1, replyTSIH, 0, 0, resp)
		}
		if au, ok := keys["authmethod"]; ok && !csvHas(au, "CHAP") {
			return c.rejectLogin(p, csg, nsg, 0x02, 0x01)
		}
		var ib [1]byte
		_, _ = rand.Read(ib[:])
		c.chapI = ib[0]
		c.chapC = make([]byte, 16)
		_, _ = rand.Read(c.chapC)
		c.chapSent = true
		resp := make([]kv, 0, 5)
		if c.targetRequested != "" {
			resp = append(resp, kv{"TargetName", c.srv.cfg.IQN})
		}
		resp = append(resp,
			kv{"AuthMethod", "CHAP"},
			kv{"CHAP_A", "5"},
			kv{"CHAP_I", strconv.Itoa(int(c.chapI))},
			kv{"CHAP_C", "0x" + hex.EncodeToString(c.chapC)},
		)
		return c.sendLoginResponse(p, false, csg, 0, replyTSIH, 0, 0, resp)
	}

	if c.srv.cfg.CHAPSecret == "" {
		if au, ok := keys["authmethod"]; ok && csg == 0 {
			if !csvHas(au, "None") {
				if !csvHas(au, "CHAP") {
					return c.rejectLogin(p, csg, nsg, 0x02, 0x01)
				}
				resp := make([]kv, 0, 2)
				if c.targetRequested != "" {
					resp = append(resp, kv{"TargetName", c.srv.cfg.IQN})
				}
				resp = append(resp, kv{"AuthMethod", "None"})
				return c.sendLoginResponse(p, true, 0, 1, replyTSIH, 0, 0, resp)
			}
		}
	}

	respKeys := c.negotiate(keys)
	if c.targetRequested != "" || c.discovery {
		respKeys = append([]kv{{"TargetName", c.srv.cfg.IQN}}, respKeys...)
	}
	if T && nsg == 3 {
		// Final login response: open the backend unless this is a discovery session.
		tsih := replyTSIH
		if tsih == 0 {
			tsih = c.tsih
		}
		if !c.discovery && c.backend == nil {
			if c.srv.cfg.Open == nil {
				return c.rejectLogin(p, 1, 3, 0x03, 0x00)
			}
			backend, err := c.srv.cfg.Open(c.initiatorName)
			if err != nil {
				c.srv.logf("iniciator %s 打开后端失败: %v", c.initiatorName, err)
				return c.rejectLogin(p, 1, 3, 0x02, 0x02) // authorization failure
			}
			c.backend = backend
		}
		c.loggedIn = true
		return c.sendLoginResponse(p, true, 1, 3, tsih, 0, 0, respKeys)
	}
	if T && nsg == 1 {
		// Transit to LoginOperationalNegotiation.
		return c.sendLoginResponse(p, true, csg, 1, replyTSIH, 0, 0, respKeys)
	}
	return c.sendLoginResponse(p, T, csg, nsg, replyTSIH, 0, 0, respKeys)
}

func (c *connState) sendLoginResponse(req *pdu, T bool, csg, nsg byte, tsih uint16, class, detail byte, keys []kv) error {
	var b [bhsLen]byte
	b[0] = OpLoginResp
	b[1] = (csg & 0x03) << 2
	b[1] |= nsg & 0x03
	if T {
		b[1] |= 0x80
	}
	copy(b[8:14], req.bhs[8:14])
	putUint16(b[:], 14, tsih)
	copy(b[16:20], req.bhs[16:20])
	putUint32(b[:], 24, c.nextStatSN())
	putUint32(b[:], 28, c.expCmdSN)
	putUint32(b[:], 32, c.maxCmdSN())
	b[36] = class
	b[37] = detail
	return c.writePDU(&b, encodeKeyValues(keys))
}

func (c *connState) negotiate(keys map[string]string) []kv {
	var out []kv
	if _, ok := keys["headerdigest"]; ok {
		out = append(out, kv{"HeaderDigest", "None"})
	}
	if _, ok := keys["datadigest"]; ok {
		out = append(out, kv{"DataDigest", "None"})
	}
	if _, ok := keys["maxrecvdatasegmentlength"]; ok {
		out = append(out, kv{"MaxRecvDataSegmentLength", strconv.Itoa(c.srv.maxRecv())})
	}
	pickMin := func(key, wire string, ours, min, max int) {
		v, ok := keys[key]
		if !ok {
			return
		}
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			if n < ours {
				ours = n
			}
		}
		if ours < min {
			ours = min
		}
		if ours > max {
			ours = max
		}
		out = append(out, kv{wire, strconv.Itoa(ours)})
	}
	pickMin("maxburstlength", "MaxBurstLength", maxBurstLength, 512, maxBurstLength)
	pickMin("firstburstlength", "FirstBurstLength", firstBurstLength, 512, maxBurstLength)
	pickMin("maxoutstandingr2t", "MaxOutstandingR2T", 1, 1, 16)
	pickMin("defaulttime2wait", "DefaultTime2Wait", 2, 0, 3600)
	pickMin("defaulttime2retain", "DefaultTime2Retain", 20, 0, 3600)
	if v, ok := keys["immediatedata"]; ok {
		if strings.EqualFold(v, "Yes") {
			out = append(out, kv{"ImmediateData", "Yes"})
		} else {
			out = append(out, kv{"ImmediateData", "No"})
		}
	}
	if _, ok := keys["initialr2t"]; ok {
		out = append(out, kv{"InitialR2T", "Yes"})
	}
	if _, ok := keys["datapduinorder"]; ok {
		out = append(out, kv{"DataPDUInOrder", "Yes"})
	}
	if _, ok := keys["datasequenceinorder"]; ok {
		out = append(out, kv{"DataSequenceInOrder", "Yes"})
	}
	if _, ok := keys["errorrecoverylevel"]; ok {
		out = append(out, kv{"ErrorRecoveryLevel", "0"})
	}
	if _, ok := keys["maxconnections"]; ok {
		out = append(out, kv{"MaxConnections", "1"})
	}
	return out
}

func (c *connState) handleText(p *pdu) error {
	keys := parseKeyValues(p.data)
	var out []kv
	if v, ok := keys["sendtargets"]; ok {
		v = strings.TrimSpace(v)
		if v == "" || strings.EqualFold(v, "All") || strings.EqualFold(v, c.srv.cfg.IQN) {
			out = append(out, kv{"TargetName", c.srv.cfg.IQN})
		}
	}
	var b [bhsLen]byte
	b[0] = OpTextResp
	b[1] = p.bhs[1] & 0xC0
	copy(b[8:16], p.bhs[8:16])
	copy(b[16:20], p.bhs[16:20])
	putUint32(b[:], 20, reservedTag)
	putUint32(b[:], 24, c.nextStatSN())
	putUint32(b[:], 28, c.expCmdSN)
	putUint32(b[:], 32, c.maxCmdSN())
	return c.writePDU(&b, encodeKeyValues(out))
}

func (c *connState) handleNOPOut(p *pdu) error {
	itt := getUint32(p.bhs[:], 16)
	if itt == reservedTag {
		return nil
	}
	max := c.peerMaxDSL
	if max < 0 {
		max = 0
	}
	data := p.data
	if len(data) > max {
		data = data[:max]
	}
	var b [bhsLen]byte
	b[0] = OpNOPIn
	b[1] = 0x80
	copy(b[8:16], p.bhs[8:16])
	putUint32(b[:], 16, itt)
	putUint32(b[:], 20, reservedTag)
	putUint32(b[:], 24, c.nextStatSN())
	putUint32(b[:], 28, c.expCmdSN)
	putUint32(b[:], 32, c.maxCmdSN())
	return c.writePDU(&b, data)
}

func (c *connState) handleLogout(p *pdu) error {
	var b [bhsLen]byte
	b[0] = OpLogoutResp
	b[1] = 0x80
	b[2] = 0 // response: session/connection closed
	copy(b[16:20], p.bhs[16:20])
	putUint32(b[:], 24, c.nextStatSN())
	putUint32(b[:], 28, c.expCmdSN)
	putUint32(b[:], 32, c.maxCmdSN())
	putUint16(b[:], 40, 2) // Time2Wait
	putUint16(b[:], 42, 0) // Time2Retain
	err := c.writePDU(&b, nil)
	c.closing = true
	return err
}

func (c *connState) handleTaskMgmt(p *pdu) error {
	var b [bhsLen]byte
	b[0] = OpTaskMgmtRsp
	b[1] = 0x80
	b[2] = 0 // function complete
	copy(b[8:16], p.bhs[8:16])
	putUint32(b[:], 16, getUint32(p.bhs[:], 16))
	putUint32(b[:], 24, c.nextStatSN())
	putUint32(b[:], 28, c.expCmdSN)
	putUint32(b[:], 32, c.maxCmdSN())
	return c.writePDU(&b, nil)
}

func (c *connState) handleSCSI(p *pdu) error {
	if !c.loggedIn {
		return errors.New("重登录阶段收到 SCSI 命令")
	}
	itt := getUint32(p.bhs[:], 16)
	expected := getUint32(p.bhs[:], 20)
	lun := p.bhs[8:16]
	cdb := p.bhs[32:48]
	if !isLUNZero(lun) {
		return c.sendSCSIResp(itt, StatusCheckCondition, sense(0x05, 0x25, 0x00), 0, 0, false)
	}
	if isWriteCommand(cdb[0]) {
		data := make([]byte, 0, minInt(int(expected), int(maxBurstLength)))
		if len(p.data) > 0 {
			data = append(data, p.data...)
		}
		if uint32(len(data)) > expected {
			data = data[:expected]
		}
		if uint32(len(data)) < expected {
			r2tSN := uint32(0)
			off := uint32(len(data))
			remaining := expected - off
			for remaining > 0 {
				chunk := remaining
				if chunk > maxBurstLength {
					chunk = maxBurstLength
				}
				ttt := c.nextTTT()
				if err := c.sendR2T(p, itt, ttt, r2tSN, off, chunk); err != nil {
					return err
				}
				r2tSN++
				buf := make([]byte, chunk)
				got := uint32(0)
				for got < chunk {
					dp, err := readPDU(c.conn)
					if err != nil {
						return err
					}
					if dp.bhs[0]&0x3f != OpDataOut {
						return fmt.Errorf("等待 Data-Out 时收到 opcode 0x%02x", dp.bhs[0]&0x3f)
					}
					if getUint32(dp.bhs[:], 16) != itt {
						return errors.New("Data-Out ITT 不匹配")
					}
					if getUint32(dp.bhs[:], 20) != ttt {
						return errors.New("Data-Out Target Transfer Tag 不匹配")
					}
					doff := getUint32(dp.bhs[:], 40)
					if doff < off || doff >= off+chunk {
						return errors.New("Data-Out 偏移越界")
					}
					rel := doff - off
					if rel+uint32(len(dp.data)) > chunk {
						return errors.New("Data-Out 数据超出请求长度")
					}
					copy(buf[rel:], dp.data)
					got += uint32(len(dp.data))
					if dp.bhs[1]&0x80 != 0 && got < chunk {
						return errors.New("Data-Out 提前置 Final 位")
					}
				}
				data = append(data, buf...)
				off += chunk
				remaining -= chunk
			}
		}
		_, status, sns := executeSCSI(c.backend, cdb, data)
		return c.sendSCSIResp(itt, status, sns, 0, 0, false)
	}

	dataOut, status, sns := executeSCSI(c.backend, cdb, nil)
	if status == StatusGood && len(dataOut) > 0 && expected > 0 {
		if uint32(len(dataOut)) > expected {
			dataOut = dataOut[:expected]
		}
		expDataSN, err := c.sendDataIn(p, itt, lun, dataOut)
		if err != nil {
			return err
		}
		residual := uint32(0)
		underflow := false
		if expected > uint32(len(dataOut)) {
			residual = expected - uint32(len(dataOut))
			underflow = true
		}
		return c.sendSCSIResp(itt, StatusGood, nil, expDataSN, residual, underflow)
	}
	return c.sendSCSIResp(itt, status, sns, 0, 0, false)
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func (c *connState) sendDataIn(req *pdu, itt uint32, lun []byte, data []byte) (uint32, error) {
	max := c.peerMaxDSL
	if max < minPeerMaxRecv {
		max = minPeerMaxRecv
	}
	offset := 0
	var dataSN uint32
	for offset < len(data) {
		n := len(data) - offset
		if n > max {
			n = max
		}
		final := offset+n == len(data)
		var b [bhsLen]byte
		b[0] = OpDataIn
		if final {
			b[1] = 0x80
		}
		copy(b[8:16], lun)
		putUint32(b[:], 16, itt)
		putUint32(b[:], 20, reservedTag)
		putUint32(b[:], 28, c.expCmdSN)
		putUint32(b[:], 32, c.maxCmdSN())
		putUint32(b[:], 36, dataSN)
		putUint32(b[:], 40, uint32(offset))
		putUint32(b[:], 44, 0)
		if err := c.writePDU(&b, data[offset:offset+n]); err != nil {
			return dataSN, err
		}
		offset += n
		dataSN++
	}
	return dataSN, nil
}

func (c *connState) sendR2T(req *pdu, itt, ttt, r2tsn, offset, length uint32) error {
	var b [bhsLen]byte
	b[0] = OpR2T
	b[1] = 0x80
	copy(b[8:16], req.bhs[8:16])
	putUint32(b[:], 16, itt)
	putUint32(b[:], 20, ttt)
	putUint32(b[:], 24, c.nextStatSN())
	putUint32(b[:], 28, c.expCmdSN)
	putUint32(b[:], 32, c.maxCmdSN())
	putUint32(b[:], 36, r2tsn)
	putUint32(b[:], 40, offset)
	putUint32(b[:], 44, length)
	return c.writePDU(&b, nil)
}

func (c *connState) sendSCSIResp(itt uint32, status byte, senseData []byte, expDataSN, residual uint32, underflow bool) error {
	var b [bhsLen]byte
	b[0] = OpSCSIResp
	b[1] = 0x80
	if underflow {
		b[1] |= 0x02 // U bit
	}
	b[2] = 0 // command completed at target
	b[3] = status
	putUint32(b[:], 16, itt)
	putUint32(b[:], 24, c.nextStatSN())
	putUint32(b[:], 28, c.expCmdSN)
	putUint32(b[:], 32, c.maxCmdSN())
	putUint32(b[:], 36, expDataSN)
	putUint32(b[:], 44, residual)
	var data []byte
	if status == StatusCheckCondition && len(senseData) > 0 {
		data = make([]byte, 2+len(senseData))
		binary.BigEndian.PutUint16(data[0:2], uint16(len(senseData)))
		copy(data[2:], senseData)
	}
	return c.writePDU(&b, data)
}
