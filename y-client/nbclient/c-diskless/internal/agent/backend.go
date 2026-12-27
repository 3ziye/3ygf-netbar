package agent

import (
	"context"
	"fmt"
	"time"

	"netbar-common/iscsi"
)

// EnsureMounted makes sure a diskless session is mounted (using the agent's
// configured machine ID/image) and returns its metadata.
func (a *Agent) EnsureMounted(ctx context.Context) (Session, error) {
	s, err := a.ensureSession(ctx)
	if err != nil {
		return Session{}, err
	}
	return *s, nil
}

// BlockBackend returns an iSCSI block backend backed by this agent's HTTP
// block proxy (read cache, buffered diff writes, flush, remount).
func (a *Agent) BlockBackend() iscsi.Backend { return &blockBackend{a: a} }

func (a *Agent) ioTimeout() time.Duration {
	d := a.cfg.RequestTimeout
	if d <= 0 {
		d = 15 * time.Second
	}
	d += time.Duration(a.cfg.RetryCount+1)*a.cfg.RetryInterval + 2*time.Second
	if d < 10*time.Second {
		d = 10 * time.Second
	}
	return d
}

func (a *Agent) sessionMeta() (Session, error) {
	ctx, cancel := context.WithTimeout(context.Background(), a.ioTimeout())
	defer cancel()
	return a.EnsureMounted(ctx)
}

type blockBackend struct {
	a *Agent
}

func (b *blockBackend) Size() int64 {
	b.a.mu.Lock()
	var sz int64
	if b.a.session != nil {
		sz = b.a.session.ImageSize
	}
	b.a.mu.Unlock()
	if sz > 0 {
		return sz
	}
	sess, err := b.a.sessionMeta()
	if err != nil {
		return 0
	}
	return sess.ImageSize
}

func (b *blockBackend) ReadAt(p []byte, off int64) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	sess, err := b.a.sessionMeta()
	if err != nil {
		return 0, err
	}
	if off < 0 || off+int64(len(p)) > sess.ImageSize {
		return 0, fmt.Errorf("读取越界 off=%d len=%d size=%d", off, len(p), sess.ImageSize)
	}
	chunk := sess.ChunkSize
	if chunk <= 0 {
		chunk = DefaultChunkSize
	}
	ctx, cancel := context.WithTimeout(context.Background(), b.a.ioTimeout())
	defer cancel()
	done := 0
	for done < len(p) {
		pos := off + int64(done)
		idx := pos / chunk
		within := pos % chunk
		data, err := b.a.ReadChunk(ctx, idx)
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
			pc := within + i
			if pc < int64(len(data)) {
				p[done+int(i)] = data[pc]
			} else {
				p[done+int(i)] = 0
			}
		}
		done += int(avail)
	}
	return done, nil
}

func (b *blockBackend) WriteAt(p []byte, off int64) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	sess, err := b.a.sessionMeta()
	if err != nil {
		return 0, err
	}
	if off < 0 || off+int64(len(p)) > sess.ImageSize {
		return 0, fmt.Errorf("写入越界 off=%d len=%d size=%d", off, len(p), sess.ImageSize)
	}
	chunk := sess.ChunkSize
	if chunk <= 0 {
		chunk = DefaultChunkSize
	}
	ctx, cancel := context.WithTimeout(context.Background(), b.a.ioTimeout())
	defer cancel()
	written := 0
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
		cur, err := b.a.ReadChunk(ctx, idx)
		if err != nil {
			return written, err
		}
		copy(buf, cur)
		n := int64(len(p))
		if within+n > chunkLen {
			n = chunkLen - within
		}
		copy(buf[within:within+n], p[:n])
		if err := b.a.WriteChunk(ctx, idx, buf); err != nil {
			return written, err
		}
		p = p[n:]
		off += n
		written += int(n)
	}
	return written, nil
}

func (b *blockBackend) Sync() error {
	ctx, cancel := context.WithTimeout(context.Background(), b.a.ioTimeout())
	defer cancel()
	_, err := b.a.Flush(ctx)
	return err
}

func (b *blockBackend) Close() error { return nil }
