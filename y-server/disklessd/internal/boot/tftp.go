package boot

import (
	"context"
	"encoding/binary"
	"net"
	"strconv"
	"strings"
	"time"
)

const (
	tftpRRQ   = 1
	tftpWRQ   = 2
	tftpData  = 3
	tftpAck   = 4
	tftpError = 5
	tftpOACK  = 6
)

func (s *Server) serveTFTP(ctx context.Context) {
	addr, err := udpAddrFromString(s.cfg.TFTPAddr)
	if err != nil {
		s.log("TFTP 地址非法（跳过）: %v", err)
		return
	}
	pc, err := net.ListenUDP("udp4", addr)
	if err != nil {
		s.log("TFTP 监听 %s 失败（跳过，PXE 固件分发不可用）: %v", s.cfg.TFTPAddr, err)
		return
	}
	s.log("[disklessd] TFTP 监听 %s（目录=%s）", s.cfg.TFTPAddr, s.cfg.BootDir)
	s.serveTFTPConn(ctx, pc)
}

// serveTFTPConn serves TFTP requests arriving on pc until ctx is cancelled.
func (s *Server) serveTFTPConn(ctx context.Context, pc *net.UDPConn) {
	defer pc.Close()
	stop := context.AfterFunc(ctx, func() { _ = pc.Close() })
	defer stop()
	buf := make([]byte, 4096)
	for {
		n, from, err := pc.ReadFromUDP(buf)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			continue
		}
		pkt := append([]byte(nil), buf[:n]...)
		go s.handleTFTP(ctx, pkt, from)
	}
}

func (s *Server) handleTFTP(ctx context.Context, req []byte, peer *net.UDPAddr) {
	if len(req) < 4 {
		return
	}
	op := binary.BigEndian.Uint16(req[:2])
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
	if err != nil {
		return
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	sendErr := func(code uint16, msg string) {
		pkt := make([]byte, 4+len(msg)+1)
		binary.BigEndian.PutUint16(pkt[0:2], tftpError)
		binary.BigEndian.PutUint16(pkt[2:4], code)
		copy(pkt[4:], msg)
		_ = conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
		_, _ = conn.WriteToUDP(pkt, peer)
	}

	if op == tftpWRQ {
		sendErr(2, "write not allowed")
		return
	}
	if op != tftpRRQ {
		return
	}
	parts := splitNull(req[2:])
	if len(parts) < 2 {
		sendErr(4, "bad request")
		return
	}
	filename := strings.TrimLeft(parts[0], "/")
	mode := strings.ToLower(parts[1])
	if mode != "octet" && mode != "netascii" {
		sendErr(4, "unsupported mode")
		return
	}
	data, ok, err := s.firmware(filename)
	if err != nil {
		sendErr(0, "internal error")
		return
	}
	if !ok {
		sendErr(1, "file not found")
		return
	}

	// TFTP options (RFC 2347): blksize, tsize, timeout.
	blksize := 512
	timeout := time.Second
	var oackOpts []string
	for i := 2; i+1 < len(parts); i += 2 {
		k := strings.ToLower(parts[i])
		v := parts[i+1]
		switch k {
		case "blksize":
			n, err := strconv.Atoi(v)
			if err != nil || n < 8 {
				sendErr(8, "bad blksize")
				return
			}
			if n > 1468 {
				n = 1468
			}
			blksize = n
			oackOpts = append(oackOpts, "blksize", strconv.Itoa(n))
		case "tsize":
			oackOpts = append(oackOpts, "tsize", strconv.Itoa(len(data)))
		case "timeout":
			n, err := strconv.Atoi(v)
			if err == nil && n >= 1 && n <= 255 {
				timeout = time.Duration(n) * time.Second
				oackOpts = append(oackOpts, "timeout", strconv.Itoa(n))
			}
		}
	}

	if len(oackOpts) > 0 {
		oack := []byte{0, tftpOACK}
		for _, v := range oackOpts {
			oack = append(oack, v...)
			oack = append(oack, 0)
		}
		if !sendPktExpectAck(conn, oack, peer, 0, timeout) {
			return
		}
	}

	block := uint16(1)
	for offset := 0; ; {
		end := offset + blksize
		if end > len(data) {
			end = len(data)
		}
		payload := data[offset:end]
		pkt := make([]byte, 4+len(payload))
		binary.BigEndian.PutUint16(pkt[0:2], tftpData)
		binary.BigEndian.PutUint16(pkt[2:4], block)
		copy(pkt[4:], payload)
		if !sendPktExpectAck(conn, pkt, peer, block, timeout) {
			return
		}
		offset = end
		if len(payload) < blksize {
			return
		}
		block++
		if block == 0 {
			return
		}
	}
}

// sendPktExpectAck retransmits pkt until an ACK with wantBlock arrives.
func sendPktExpectAck(conn *net.UDPConn, pkt []byte, peer *net.UDPAddr, wantBlock uint16, timeout time.Duration) bool {
	for attempt := 0; attempt < 6; attempt++ {
		_ = conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
		if _, err := conn.WriteToUDP(pkt, peer); err != nil {
			return false
		}
		deadline := time.Now().Add(timeout)
		for {
			_ = conn.SetReadDeadline(deadline)
			buf := make([]byte, 1024)
			n, from, err := conn.ReadFromUDP(buf)
			if err != nil {
				break // timeout: retransmit
			}
			if from == nil || !from.IP.Equal(peer.IP) || from.Port != peer.Port || n < 4 {
				continue
			}
			rop := binary.BigEndian.Uint16(buf[0:2])
			if rop == tftpError {
				return false
			}
			if rop == tftpAck && binary.BigEndian.Uint16(buf[2:4]) == wantBlock {
				return true
			}
		}
	}
	return false
}

func splitNull(b []byte) []string {
	var out []string
	start := 0
	for i, c := range b {
		if c == 0 {
			out = append(out, string(b[start:i]))
			start = i + 1
		}
	}
	if start < len(b) {
		out = append(out, string(b[start:]))
	}
	return out
}
