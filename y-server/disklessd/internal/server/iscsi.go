package server

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"unicode"

	"netbar-common/iscsi"
)

// ISCSIOptions configures the server-side iSCSI target that exposes each
// machine's diskless session as LUN 0 (used by iPXE SAN boot and native OS
// iSCSI initiators on the server LAN).
type ISCSIOptions struct {
	Addr            string
	IQN             string
	InitiatorPrefix string
	Image           string
	CHAPUser        string
	CHAPSecret      string
	Logf            func(format string, args ...any)
}

// MachineIDFromInitiator derives the machine ID from an iSCSI initiator name.
// initiator-iqn is normally "iqn.2024-01.netbar:<machine-id>" (prefix from
// config); otherwise the suffix after the last ':' is used (for example the
// Microsoft iSCSI Initiator default "iqn.1991-05.com.microsoft:pc-01").
func MachineIDFromInitiator(initiator, prefix string) string {
	name := strings.TrimSpace(initiator)
	if name == "" {
		return ""
	}
	var cand string
	if prefix != "" && len(name) >= len(prefix) && strings.EqualFold(name[:len(prefix)], prefix) {
		cand = name[len(prefix):]
	} else if i := strings.LastIndexByte(name, ':'); i >= 0 && i+1 < len(name) {
		cand = name[i+1:]
	} else {
		cand = name
	}
	var b strings.Builder
	for _, r := range cand {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r), r == '-', r == '_', r == '.', r == '@':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 64 {
		out = out[:64]
	}
	return out
}

// ISCSITarget builds the iSCSI target service for opt (exposed separately
// so tests and callers can control the listener).
func (s *Server) ISCSITarget(opt ISCSIOptions) *iscsi.Server {
	logf := opt.Logf
	if logf == nil {
		logf = s.logf
	}
	return iscsi.NewServer(iscsi.Config{
		IQN:        opt.IQN,
		CHAPUser:   opt.CHAPUser,
		CHAPSecret: opt.CHAPSecret,
		Logf:       logf,
		Open: func(initiator string) (iscsi.Backend, error) {
			machineID := MachineIDFromInitiator(initiator, opt.InitiatorPrefix)
			if machineID == "" {
				return nil, fmt.Errorf("无法从 iSCSI 发起端 %q 解析机位", initiator)
			}
			sess, err := s.MountSession(machineID, opt.Image)
			if err != nil {
				return nil, err
			}
			logf("[disklessd] iSCSI 会话已连接 machine=%s image=%s session=%s initiator=%s", machineID, sess.Image, sess.ID, initiator)
			return &sessionBackend{s: s, sess: sess}, nil
		},
	})
}

// ServeISCSI runs an iSCSI target that mounts a diskless session per initiator
// machine ID and maps LUN 0 reads/writes to the session's chunk storage.
func (s *Server) ServeISCSI(ctx context.Context, opt ISCSIOptions) error {
	if strings.TrimSpace(opt.Addr) == "" {
		return nil
	}
	return s.ISCSITarget(opt).ListenAndServe(ctx, opt.Addr)
}

// sessionBackend adapts one diskless Session to iscsi.Backend.
type sessionBackend struct {
	s    *Server
	sess *Session
	mu   sync.Mutex
}

func (b *sessionBackend) Size() int64 { return b.sess.ImageSize }

func (b *sessionBackend) ReadAt(p []byte, off int64) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.s.readSessionRange(b.sess, p, off)
}

func (b *sessionBackend) WriteAt(p []byte, off int64) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.sess.ioMu.Lock()
	defer b.sess.ioMu.Unlock()
	if err := b.s.writeSessionRange(b.sess, p, off); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (b *sessionBackend) Sync() error { return nil }

func (b *sessionBackend) Close() error { return nil }

// readSessionRange reads bytes across chunk boundaries using the session's
// diff-first read path (short overlay chunks are zero-filled to chunk length).
func (s *Server) readSessionRange(sess *Session, p []byte, off int64) (int, error) {
	if off < 0 || off+int64(len(p)) > sess.ImageSize {
		return 0, fmt.Errorf("读取越界 off=%d len=%d size=%d", off, len(p), sess.ImageSize)
	}
	chunk := sess.ChunkSize
	if chunk <= 0 {
		chunk = s.chunk
	}
	done := 0
	for done < len(p) {
		pos := off + int64(done)
		idx := pos / chunk
		within := pos % chunk
		data, err := s.ReadChunk(sess.ID, idx, true)
		if err != nil {
			return done, err
		}
		chunkEnd := (idx + 1) * chunk
		if chunkEnd > sess.ImageSize {
			chunkEnd = sess.ImageSize
		}
		avail := chunkEnd - pos
		if want := int64(len(p) - done); avail > want {
			avail = want
		}
		for i := int64(0); i < avail; i++ {
			posInChunk := within + i
			if posInChunk < int64(len(data)) {
				p[done+int(i)] = data[posInChunk]
			} else {
				p[done+int(i)] = 0
			}
		}
		done += int(avail)
	}
	return done, nil
}

// writeSessionRange performs chunk-level read-modify-write for partial
// sectors and persists modified chunks as diff blocks.
func (s *Server) writeSessionRange(sess *Session, p []byte, off int64) error {
	if off < 0 || off+int64(len(p)) > sess.ImageSize {
		return fmt.Errorf("写入越界 off=%d len=%d size=%d", off, len(p), sess.ImageSize)
	}
	chunk := sess.ChunkSize
	if chunk <= 0 {
		chunk = s.chunk
	}
	for len(p) > 0 {
		idx := off / chunk
		within := off % chunk
		chunkStart := idx * chunk
		chunkEnd := chunkStart + chunk
		if chunkEnd > sess.ImageSize {
			chunkEnd = sess.ImageSize
		}
		chunkLen := chunkEnd - chunkStart
		buf := make([]byte, chunkLen)
		cur, err := s.ReadChunk(sess.ID, idx, true)
		if err != nil {
			return err
		}
		copy(buf, cur)
		n := int64(len(p))
		if within+n > chunkLen {
			n = chunkLen - within
		}
		copy(buf[within:within+n], p[:n])
		if err := s.WriteChunk(sess.ID, idx, buf); err != nil {
			return err
		}
		p = p[n:]
		off += n
	}
	return nil
}
