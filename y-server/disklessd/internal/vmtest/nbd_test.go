package vmtest

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

type memBackend struct {
	data    []byte
	flushes int
}

func (m *memBackend) Size() int64 { return int64(len(m.data)) }

func (m *memBackend) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 || off > int64(len(m.data)) {
		return 0, io.EOF
	}
	n := copy(p, m.data[off:])
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

func (m *memBackend) WriteAt(p []byte, off int64) (int, error) {
	if off < 0 || off > int64(len(m.data)) {
		return 0, io.ErrShortWrite
	}
	n := copy(m.data[off:], p)
	if n < len(p) {
		return n, io.ErrShortWrite
	}
	return n, nil
}

func (m *memBackend) Flush() error {
	m.flushes++
	return nil
}

func (m *memBackend) Close() error { return nil }

type nbdTestClient struct {
	t    *testing.T
	r    *bufio.Reader
	w    *bufio.Writer
	conn net.Conn
}

func newNBDTestClient(t *testing.T) (*nbdTestClient, <-chan error, *memBackend) {
	t.Helper()
	cconn, sconn := net.Pipe()
	backend := &memBackend{data: make([]byte, 4096)}
	errCh := make(chan error, 1)
	go func() { errCh <- ServeNBD(sconn, backend) }()
	c := &nbdTestClient{t: t, r: bufio.NewReader(cconn), w: bufio.NewWriter(cconn), conn: cconn}
	t.Cleanup(func() { _ = cconn.Close() })
	return c, errCh, backend
}

func (c *nbdTestClient) write(b []byte) {
	c.t.Helper()
	if _, err := c.w.Write(b); err != nil {
		c.t.Fatalf("写 NBD 数据失败: %v", err)
	}
}

func (c *nbdTestClient) flush() {
	c.t.Helper()
	if err := c.w.Flush(); err != nil {
		c.t.Fatalf("刷写 NBD 数据失败: %v", err)
	}
}

func (c *nbdTestClient) readN(n int) []byte {
	c.t.Helper()
	b := make([]byte, n)
	if _, err := io.ReadFull(c.r, b); err != nil {
		c.t.Fatalf("读取 %d 字节 NBD 数据失败: %v", n, err)
	}
	return b
}

func (c *nbdTestClient) readU16() uint16 {
	c.t.Helper()
	return binary.BigEndian.Uint16(c.readN(2))
}

func (c *nbdTestClient) readU32() uint32 {
	c.t.Helper()
	return binary.BigEndian.Uint32(c.readN(4))
}

func (c *nbdTestClient) readU64() uint64 {
	c.t.Helper()
	return binary.BigEndian.Uint64(c.readN(8))
}

func (c *nbdTestClient) handshake(flags uint32) uint16 {
	c.t.Helper()
	if got := c.readU64(); got != nbdMagic {
		c.t.Fatalf("NBDMAGIC = %#x，期望 %#x", got, uint64(nbdMagic))
	}
	if got := c.readU64(); got != nbdIHaveOpt {
		c.t.Fatalf("IHAVEOPT = %#x，期望 %#x", got, uint64(nbdIHaveOpt))
	}
	hs := c.readU16()
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], flags)
	c.write(b[:])
	c.flush()
	return hs
}

func (c *nbdTestClient) sendOption(opt uint32, data []byte) {
	c.t.Helper()
	var hdr [16]byte
	binary.BigEndian.PutUint64(hdr[0:8], nbdIHaveOpt)
	binary.BigEndian.PutUint32(hdr[8:12], opt)
	binary.BigEndian.PutUint32(hdr[12:16], uint32(len(data)))
	c.write(hdr[:])
	c.write(data)
	c.flush()
}

func (c *nbdTestClient) readOptionReply() (opt, repType uint32, data []byte) {
	c.t.Helper()
	if got := c.readU64(); got != nbdRepMagic {
		c.t.Fatalf("选项回复魔数 = %#x，期望 %#x", got, uint64(nbdRepMagic))
	}
	opt = c.readU32()
	repType = c.readU32()
	length := c.readU32()
	if length > 1024 {
		c.t.Fatalf("选项回复数据过长: %d", length)
	}
	return opt, repType, c.readN(int(length))
}

func (c *nbdTestClient) sendRequest(flags, cmd uint16, handle, off uint64, length uint32, payload []byte) {
	c.t.Helper()
	var hdr [28]byte
	binary.BigEndian.PutUint32(hdr[0:4], nbdRequestMag)
	binary.BigEndian.PutUint16(hdr[4:6], flags)
	binary.BigEndian.PutUint16(hdr[6:8], cmd)
	binary.BigEndian.PutUint64(hdr[8:16], handle)
	binary.BigEndian.PutUint64(hdr[16:24], off)
	binary.BigEndian.PutUint32(hdr[24:28], length)
	c.write(hdr[:])
	if len(payload) > 0 {
		c.write(payload)
	}
	c.flush()
}

func (c *nbdTestClient) readSimpleReply() (errCode uint32, handle uint64) {
	c.t.Helper()
	if got := c.readU32(); got != nbdSimpleReply {
		c.t.Fatalf("简单回复魔数 = %#x，期望 %#x", got, uint64(nbdSimpleReply))
	}
	errCode = c.readU32()
	handle = c.readU64()
	return errCode, handle
}

func (c *nbdTestClient) request(flags, cmd uint16, handle, off uint64, length uint32, payload []byte) (uint32, uint64) {
	c.t.Helper()
	c.sendRequest(flags, cmd, handle, off, length, payload)
	return c.readSimpleReply()
}

func waitNBDDone(t *testing.T, errCh <-chan error) error {
	t.Helper()
	select {
	case err := <-errCh:
		return err
	case <-time.After(3 * time.Second):
		t.Fatal("等待 ServeNBD 退出超时")
		return nil
	}
}

func nbdGoData(name string, infoTypes ...uint16) []byte {
	var b bytes.Buffer
	_ = binary.Write(&b, binary.BigEndian, uint32(len(name)))
	b.WriteString(name)
	_ = binary.Write(&b, binary.BigEndian, uint16(len(infoTypes)))
	for _, it := range infoTypes {
		_ = binary.Write(&b, binary.BigEndian, it)
	}
	return b.Bytes()
}

func TestServeNBDGoReadWriteFlush(t *testing.T) {
	c, errCh, backend := newNBDTestClient(t)
	if hs := c.handshake(clientFlagFixedNewstyle | clientFlagNoZeroes); hs != hsFlagFixedNewstyle|hsFlagNoZeroes {
		t.Fatalf("握手标志 = %#x", hs)
	}

	// 不支持的选项应回复 ERR_UNSUP 并继续协商。
	c.sendOption(optStructuredReply, nil)
	opt, rep, _ := c.readOptionReply()
	if opt != optStructuredReply || rep != repErrUnsup {
		t.Fatalf("结构化回复选项应答 = (%d,%#x)，期望 (%d,%#x)", opt, rep, optStructuredReply, uint32(repErrUnsup))
	}

	c.sendOption(optGo, nbdGoData("vmdisk", infoBlockSize))
	opt, rep, data := c.readOptionReply()
	if opt != optGo || rep != repInfo || len(data) != 12 {
		t.Fatalf("NBD_INFO_EXPORT 回复 = (%d,%#x,%d)", opt, rep, len(data))
	}
	if got := binary.BigEndian.Uint16(data[0:2]); got != infoExport {
		t.Fatalf("信息类型 = %d，期望 %d", got, infoExport)
	}
	if got := binary.BigEndian.Uint64(data[2:10]); got != 4096 {
		t.Fatalf("导出租大小 = %d，期望 4096", got)
	}
	if got := binary.BigEndian.Uint16(data[10:12]); got != transFlagHasFlags|transFlagSendFlush {
		t.Fatalf("传输标志 = %#x", got)
	}
	opt, rep, data = c.readOptionReply()
	if opt != optGo || rep != repInfo || len(data) != 14 {
		t.Fatalf("NBD_INFO_BLOCK_SIZE 回复 = (%d,%#x,%d)", opt, rep, len(data))
	}
	if got := binary.BigEndian.Uint16(data[0:2]); got != infoBlockSize {
		t.Fatalf("块大小信息类型 = %d", got)
	}
	if min, pref, max := binary.BigEndian.Uint32(data[2:6]), binary.BigEndian.Uint32(data[6:10]), binary.BigEndian.Uint32(data[10:14]); min != 1 || pref != 4096 || max != 32<<20 {
		t.Fatalf("块大小信息 = min=%d pref=%d max=%d", min, pref, max)
	}
	opt, rep, data = c.readOptionReply()
	if opt != optGo || rep != repAck || len(data) != 0 {
		t.Fatalf("NBD_OPT_GO 结束应答 = (%d,%#x,%d)", opt, rep, len(data))
	}

	// WRITE + FUA
	if errCode, handle := c.request(1, cmdWrite, 1, 512, 5, []byte("hello")); errCode != 0 || handle != 1 {
		t.Fatalf("WRITE(FUA) 回复 = (%d,%d)", errCode, handle)
	}
	if string(backend.data[512:517]) != "hello" {
		t.Fatalf("后端数据 = %q", backend.data[512:517])
	}
	if backend.flushes == 0 {
		t.Fatal("WRITE(FUA) 应触发 Flush")
	}

	// READ 命中刚才写入的数据
	c.sendRequest(0, cmdRead, 2, 512, 5, nil)
	if errCode, handle := c.readSimpleReply(); errCode != 0 || handle != 2 {
		t.Fatalf("READ 回复 = (%d,%d)", errCode, handle)
	}
	if got := c.readN(5); string(got) != "hello" {
		t.Fatalf("READ 数据 = %q，期望 hello", got)
	}

	// 越界 READ / WRITE 返回 EINVAL
	if errCode, handle := c.request(0, cmdRead, 3, 4090, 10, nil); errCode != nbdEINVAL || handle != 3 {
		t.Fatalf("越界 READ 回复 = (%d,%d)", errCode, handle)
	}
	if errCode, handle := c.request(0, cmdWrite, 4, 4096, 1, []byte("x")); errCode != nbdEINVAL || handle != 4 {
		t.Fatalf("越界 WRITE 回复 = (%d,%d)", errCode, handle)
	}

	// FLUSH 正常、TRIM 不支持、未知命令 EINVAL
	if errCode, handle := c.request(0, cmdFlush, 5, 0, 0, nil); errCode != 0 || handle != 5 {
		t.Fatalf("FLUSH 回复 = (%d,%d)", errCode, handle)
	}
	if errCode, handle := c.request(0, cmdTrim, 6, 0, 4096, nil); errCode != nbdENOTSUP || handle != 6 {
		t.Fatalf("TRIM 回复 = (%d,%d)", errCode, handle)
	}
	if errCode, handle := c.request(0, 99, 7, 0, 0, nil); errCode != nbdEINVAL || handle != 7 {
		t.Fatalf("未知命令回复 = (%d,%d)", errCode, handle)
	}

	// DISC 结束服务
	c.sendRequest(0, cmdDisc, 8, 0, 0, nil)
	if err := waitNBDDone(t, errCh); err != nil {
		t.Fatalf("ServeNBD 返回错误: %v", err)
	}
}

func TestServeNBDExportNameAndZeroPadding(t *testing.T) {
	c, errCh, _ := newNBDTestClient(t)
	if hs := c.handshake(clientFlagFixedNewstyle); hs != hsFlagFixedNewstyle|hsFlagNoZeroes {
		t.Fatalf("握手标志 = %#x", hs)
	}
	c.sendOption(optExportName, []byte("vmdisk"))
	if got := c.readU64(); got != 4096 {
		t.Fatalf("导出租大小 = %d，期望 4096", got)
	}
	if got := c.readU16(); got != transFlagHasFlags|transFlagSendFlush {
		t.Fatalf("传输标志 = %#x", got)
	}
	if zeros := c.readN(124); !bytes.Equal(zeros, make([]byte, 124)) {
		t.Fatal("未协商 NO_ZEROES 时导出应答后应带 124 字节零填充")
	}

	// 未协商 NO_ZEROES 时 NBD_OPT_GO 的 ACK 后也应带 124 字节零填充。
	c.sendRequest(0, cmdDisc, 1, 0, 0, nil)
	if err := waitNBDDone(t, errCh); err != nil {
		t.Fatalf("ServeNBD 返回错误: %v", err)
	}

	c2, errCh2, _ := newNBDTestClient(t)
	c2.handshake(clientFlagFixedNewstyle)
	c2.sendOption(optGo, nbdGoData("vmdisk"))
	if opt, rep, _ := c2.readOptionReply(); opt != optGo || rep != repInfo {
		t.Fatalf("NBD_INFO_EXPORT 回复 = (%d,%#x)", opt, rep)
	}
	if opt, rep, _ := c2.readOptionReply(); opt != optGo || rep != repAck {
		t.Fatalf("NBD_OPT_GO 结束应答 = (%d,%#x)", opt, rep)
	}
	if zeros := c2.readN(124); !bytes.Equal(zeros, make([]byte, 124)) {
		t.Fatal("未协商 NO_ZEROES 时 GO 结束应答后应带 124 字节零填充")
	}
	c2.sendRequest(0, cmdDisc, 2, 0, 0, nil)
	if err := waitNBDDone(t, errCh2); err != nil {
		t.Fatalf("ServeNBD 返回错误: %v", err)
	}
}

func TestServeNBDOptionsErrorsAndAbort(t *testing.T) {
	c, errCh, _ := newNBDTestClient(t)
	c.handshake(clientFlagFixedNewstyle | clientFlagNoZeroes)

	for _, opt := range []uint32{optList, optSetMetaContext, 99} {
		c.sendOption(opt, nil)
		gotOpt, rep, _ := c.readOptionReply()
		if gotOpt != opt || rep != repErrUnsup {
			t.Fatalf("选项 %d 回复 = (%d,%#x)，期望 ERR_UNSUP", opt, gotOpt, rep)
		}
	}
	// GO 数据残缺（缺 nInfo）时回复 ERR_UNSUP，连接仍可继续使用。
	c.sendOption(optGo, []byte{0, 0, 0, 6, 'v', 'm', 'd', 'i', 's', 'k'})
	if gotOpt, rep, _ := c.readOptionReply(); gotOpt != optGo || rep != repErrUnsup {
		t.Fatalf("残缺 GO 回复 = (%d,%#x)，期望 ERR_UNSUP", gotOpt, rep)
	}
	c.sendOption(optAbort, nil)
	if gotOpt, rep, data := c.readOptionReply(); gotOpt != optAbort || rep != repAck || len(data) != 0 {
		t.Fatalf("ABORT 回复 = (%d,%#x,%d)", gotOpt, rep, len(data))
	}
	if err := waitNBDDone(t, errCh); err != nil {
		t.Fatalf("ServeNBD 返回错误: %v", err)
	}
}

func TestServeNBDRejectsLegacyClient(t *testing.T) {
	cconn, sconn := net.Pipe()
	errCh := make(chan error, 1)
	go func() { errCh <- ServeNBD(sconn, &memBackend{data: make([]byte, 512)}) }()
	defer cconn.Close()
	r := bufio.NewReader(cconn)
	if _, err := io.ReadFull(r, make([]byte, 18)); err != nil {
		t.Fatalf("读取握手失败: %v", err)
	}
	// fixed newstyle 位未置位。
	if _, err := cconn.Write(make([]byte, 4)); err != nil {
		t.Fatalf("写入客户端标志失败: %v", err)
	}
	err := waitNBDDone(t, errCh)
	if err == nil || !strings.Contains(err.Error(), "fixed newstyle") {
		t.Fatalf("ServeNBD 返回 %v，期望 fixed newstyle 错误", err)
	}
}

func TestServeNBDRequestReadError(t *testing.T) {
	cconn, sconn := net.Pipe()
	backend := &errBackend{memBackend: memBackend{data: make([]byte, 512)}}
	errCh := make(chan error, 1)
	go func() { errCh <- ServeNBD(sconn, backend) }()
	defer cconn.Close()
	c := &nbdTestClient{t: t, r: bufio.NewReader(cconn), w: bufio.NewWriter(cconn), conn: cconn}
	c.handshake(clientFlagFixedNewstyle | clientFlagNoZeroes)
	c.sendOption(optGo, nbdGoData("vmdisk"))
	c.readOptionReply()
	c.readOptionReply()
	if errCode, handle := c.request(0, cmdRead, 9, 0, 8, nil); errCode != nbdEIO || handle != 9 {
		t.Fatalf("后端读错误回复 = (%d,%d)，期望 EIO", errCode, handle)
	}
	c.sendRequest(0, cmdDisc, 10, 0, 0, nil)
	if err := waitNBDDone(t, errCh); err != nil {
		t.Fatalf("ServeNBD 返回错误: %v", err)
	}
}

type errBackend struct {
	memBackend
}

func (e *errBackend) ReadAt(p []byte, off int64) (int, error) {
	return 0, errors.New("模拟读失败")
}
