package vmtest

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
)

// BlockBackend 是 NBD 导出盘的块后端。
type BlockBackend interface {
	Size() int64
	ReadAt(p []byte, off int64) (int, error)
	WriteAt(p []byte, off int64) (int, error)
	Flush() error
	Close() error
}

const (
	nbdMagic       = 0x4e42444d41474943 // "NBDMAGIC"
	nbdIHaveOpt    = 0x49484156454f5054 // "IHAVEOPT"
	nbdRepMagic    = 0x0003e889045565a9
	nbdRequestMag  = 0x25609513
	nbdSimpleReply = 0x67446698

	hsFlagFixedNewstyle = 1 << 0
	hsFlagNoZeroes      = 1 << 1

	clientFlagFixedNewstyle = 1 << 0
	clientFlagNoZeroes      = 1 << 1

	optExportName      = 1
	optAbort           = 2
	optList            = 3
	optGo              = 7
	optStructuredReply = 8
	optSetMetaContext  = 10

	repAck      = 1
	repInfo     = 3
	repErrUnsup = 0x80000001

	infoExport    = 0
	infoBlockSize = 3

	transFlagHasFlags  = 1 << 0
	transFlagSendFlush = 1 << 2

	cmdRead  = 0
	cmdWrite = 1
	cmdDisc  = 2
	cmdFlush = 3
	cmdTrim  = 4

	nbdEIO     = 5
	nbdEINVAL  = 22
	nbdENOTSUP = 95

	maxRequestLen = 64 << 20
	maxOptionLen  = 1 << 20
)

// ServeNBD 在 conn 上按 NBD 固定新样式协议（simple reply，不支持结构化回复）
// 导出一个块设备。只接受一个客户端；读到 NBD_CMD_DISC 或连接断开时返回。
func ServeNBD(conn net.Conn, b BlockBackend) error {
	defer conn.Close()
	r := bufio.NewReader(conn)
	w := bufio.NewWriter(conn)

	// 服务端握手：NBDMAGIC + IHAVEOPT + 握手标志。
	if err := writeU64(w, nbdMagic); err != nil {
		return err
	}
	if err := writeU64(w, nbdIHaveOpt); err != nil {
		return err
	}
	if err := writeU16(w, hsFlagFixedNewstyle|hsFlagNoZeroes); err != nil {
		return err
	}
	if err := w.Flush(); err != nil {
		return err
	}
	clientFlags, err := readU32(r)
	if err != nil {
		return err
	}
	if clientFlags&clientFlagFixedNewstyle == 0 {
		return errors.New("NBD 客户端未启用 fixed newstyle")
	}
	noZeroes := clientFlags&clientFlagNoZeroes != 0

	// 选项协商阶段。
	for {
		var hdr [16]byte
		if _, err := io.ReadFull(r, hdr[:]); err != nil {
			return err
		}
		if binary.BigEndian.Uint64(hdr[0:8]) != nbdIHaveOpt {
			return errors.New("NBD 选项魔数错误")
		}
		opt := binary.BigEndian.Uint32(hdr[8:12])
		length := binary.BigEndian.Uint32(hdr[12:16])
		if length > maxOptionLen {
			return fmt.Errorf("NBD 选项数据过长: %d", length)
		}
		data := make([]byte, length)
		if _, err := io.ReadFull(r, data); err != nil {
			return err
		}

		switch opt {
		case optExportName:
			if err := writeU64(w, uint64(b.Size())); err != nil {
				return err
			}
			if err := writeU16(w, transFlagHasFlags|transFlagSendFlush); err != nil {
				return err
			}
			if !noZeroes {
				if err := writeZeroes(w, 124); err != nil {
					return err
				}
			}
			if err := w.Flush(); err != nil {
				return err
			}
			return serveNBDRequests(r, w, b)

		case optAbort:
			if err := writeOptionReply(w, opt, repAck, nil); err != nil {
				return err
			}
			return w.Flush()

		case optGo:
			ok, err := replyNBDGo(w, b, opt, data, noZeroes)
			if err != nil {
				return err
			}
			if err := w.Flush(); err != nil {
				return err
			}
			if !ok {
				continue
			}
			return serveNBDRequests(r, w, b)

		case optStructuredReply, optList, optSetMetaContext:
			// 所有不支持的选项（含结构化回复、列导出、元上下文）统一回复 UNSUP，
			// 客户端会退回 simple reply / 继续协商。
			if err := writeOptionReply(w, opt, repErrUnsup, nil); err != nil {
				return err
			}
			if err := w.Flush(); err != nil {
				return err
			}

		default:
			if err := writeOptionReply(w, opt, repErrUnsup, nil); err != nil {
				return err
			}
			if err := w.Flush(); err != nil {
				return err
			}
		}
	}
}

func replyNBDGo(w *bufio.Writer, b BlockBackend, opt uint32, data []byte, noZeroes bool) (bool, error) {
	if len(data) < 6 {
		return false, writeOptionReply(w, opt, repErrUnsup, nil)
	}
	nameLen := int(binary.BigEndian.Uint32(data[0:4]))
	if nameLen < 0 || 4+nameLen+2 > len(data) {
		return false, writeOptionReply(w, opt, repErrUnsup, nil)
	}
	nInfo := int(binary.BigEndian.Uint16(data[4+nameLen : 6+nameLen]))
	reqBlockSize := false
	pos := 6 + nameLen
	for i := 0; i < nInfo && pos+2 <= len(data); i++ {
		if binary.BigEndian.Uint16(data[pos:pos+2]) == infoBlockSize {
			reqBlockSize = true
		}
		pos += 2
	}
	// NBD_INFO_EXPORT：导出大小 + 传输标志。
	info := make([]byte, 12)
	binary.BigEndian.PutUint16(info[0:2], infoExport)
	binary.BigEndian.PutUint64(info[2:10], uint64(b.Size()))
	binary.BigEndian.PutUint16(info[10:12], transFlagHasFlags|transFlagSendFlush)
	if err := writeOptionReply(w, opt, repInfo, info); err != nil {
		return false, err
	}
	if reqBlockSize {
		bs := make([]byte, 14)
		binary.BigEndian.PutUint16(bs[0:2], infoBlockSize)
		binary.BigEndian.PutUint32(bs[2:6], 1)        // 最小块：允许任意字节对齐
		binary.BigEndian.PutUint32(bs[6:10], 4096)    // 建议块
		binary.BigEndian.PutUint32(bs[10:14], 32<<20) // 最大请求 32 MiB
		if err := writeOptionReply(w, opt, repInfo, bs); err != nil {
			return false, err
		}
	}
	if err := writeOptionReply(w, opt, repAck, nil); err != nil {
		return false, err
	}
	if !noZeroes {
		if err := writeZeroes(w, 124); err != nil {
			return false, err
		}
	}
	return true, nil
}

func serveNBDRequests(r *bufio.Reader, w *bufio.Writer, b BlockBackend) error {
	for {
		var hdr [28]byte
		if _, err := io.ReadFull(r, hdr[:]); err != nil {
			if err == io.EOF || errors.Is(err, io.ErrUnexpectedEOF) {
				return nil // 客户端断开
			}
			return err
		}
		if binary.BigEndian.Uint32(hdr[0:4]) != nbdRequestMag {
			return errors.New("NBD 请求魔数错误")
		}
		flags := binary.BigEndian.Uint16(hdr[4:6])
		cmd := binary.BigEndian.Uint16(hdr[6:8])
		handle := binary.BigEndian.Uint64(hdr[8:16])
		offset := binary.BigEndian.Uint64(hdr[16:24])
		length := binary.BigEndian.Uint32(hdr[24:28])
		if length > maxRequestLen {
			return fmt.Errorf("NBD 请求过长: %d", length)
		}

		switch cmd {
		case cmdRead:
			buf := make([]byte, length)
			errCode := uint32(0)
			if int64(offset)+int64(length) > b.Size() {
				errCode = nbdEINVAL
			} else if n, err := b.ReadAt(buf, int64(offset)); err != nil || n != len(buf) {
				errCode = nbdEIO
			}
			if err := writeSimpleReply(w, errCode, handle); err != nil {
				return err
			}
			if errCode == 0 {
				if _, err := w.Write(buf); err != nil {
					return err
				}
			}
			if err := w.Flush(); err != nil {
				return err
			}

		case cmdWrite:
			buf := make([]byte, length)
			if _, err := io.ReadFull(r, buf); err != nil {
				return err
			}
			errCode := uint32(0)
			if int64(offset)+int64(length) > b.Size() {
				errCode = nbdEINVAL
			} else if n, err := b.WriteAt(buf, int64(offset)); err != nil || n != len(buf) {
				errCode = nbdEIO
			} else if flags&1 != 0 { // NBD_CMD_FLAG_FUA
				if err := b.Flush(); err != nil {
					errCode = nbdEIO
				}
			}
			if err := writeSimpleReply(w, errCode, handle); err != nil {
				return err
			}
			if err := w.Flush(); err != nil {
				return err
			}

		case cmdFlush:
			errCode := uint32(0)
			if err := b.Flush(); err != nil {
				errCode = nbdEIO
			}
			if err := writeSimpleReply(w, errCode, handle); err != nil {
				return err
			}
			if err := w.Flush(); err != nil {
				return err
			}

		case cmdTrim:
			if err := writeSimpleReply(w, nbdENOTSUP, handle); err != nil {
				return err
			}
			if err := w.Flush(); err != nil {
				return err
			}

		case cmdDisc:
			return nil

		default:
			if err := writeSimpleReply(w, nbdEINVAL, handle); err != nil {
				return err
			}
			if err := w.Flush(); err != nil {
				return err
			}
		}
	}
}

func writeOptionReply(w *bufio.Writer, opt, repType uint32, data []byte) error {
	if err := writeU64(w, nbdRepMagic); err != nil {
		return err
	}
	if err := writeU32(w, opt); err != nil {
		return err
	}
	if err := writeU32(w, repType); err != nil {
		return err
	}
	if err := writeU32(w, uint32(len(data))); err != nil {
		return err
	}
	if len(data) > 0 {
		if _, err := w.Write(data); err != nil {
			return err
		}
	}
	return nil
}

func writeSimpleReply(w *bufio.Writer, errCode uint32, handle uint64) error {
	if err := writeU32(w, nbdSimpleReply); err != nil {
		return err
	}
	if err := writeU32(w, errCode); err != nil {
		return err
	}
	return writeU64(w, handle)
}

func writeZeroes(w *bufio.Writer, n int) error {
	zeros := make([]byte, n)
	_, err := w.Write(zeros)
	return err
}

func writeU16(w *bufio.Writer, v uint16) error {
	var b [2]byte
	binary.BigEndian.PutUint16(b[:], v)
	_, err := w.Write(b[:])
	return err
}

func writeU32(w *bufio.Writer, v uint32) error {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], v)
	_, err := w.Write(b[:])
	return err
}

func writeU64(w *bufio.Writer, v uint64) error {
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], v)
	_, err := w.Write(b[:])
	return err
}

func readU32(r *bufio.Reader) (uint32, error) {
	var b [4]byte
	if _, err := io.ReadFull(r, b[:]); err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint32(b[:]), nil
}
