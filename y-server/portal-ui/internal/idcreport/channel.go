package idcreport

import (
	"bytes"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"netbar-common/authkit"
)

// ChannelMessage is one signed envelope from IDC.
type ChannelMessage struct {
	ID      string         `json:"id"`
	Type    string         `json:"type"`
	TS      int64          `json:"ts"`
	Payload map[string]any `json:"payload"`
	Sig     string         `json:"sig"`
}

// ChannelReply is returned to IDC for a delivered message.
type ChannelReply struct {
	OK    bool   `json:"ok"`
	Data  any    `json:"data,omitempty"`
	Error string `json:"error,omitempty"`
}

// ChannelDispatcher handles an inbound IDC message and returns its reply data.
// portal-ui implements this for qr.lookup / qr.approve / mobile.call / license.update / ops.command.
type ChannelDispatcher interface {
	Dispatch(msgType string, payload map[string]any) (data any, err error)
}

// SetDispatcher wires the handler for inbound channel messages.
func (r *Reporter) SetDispatcher(d ChannelDispatcher) { r.dispatcher = d }

// RunChannel is the long-poll loop. It re-logs in on 401 and verifies each
// message's HMAC signature before dispatch. Call in a goroutine when enabled.
func (r *Reporter) RunChannel() {
	if !r.Enabled() {
		return
	}
	backoff := time.Second
	for {
		if err := r.ensureToken(); err != nil {
			log.Printf("[channel] 登录失败: %v", err)
			time.Sleep(backoff)
			backoff = minDuration(backoff*2, 60*time.Second)
			continue
		}
		msg, err := r.pollOnce()
		if err != nil {
			log.Printf("[channel] 轮询失败: %v", err)
			time.Sleep(backoff)
			backoff = minDuration(backoff*2, 60*time.Second)
			continue
		}
		backoff = time.Second
		if msg == nil {
			continue // empty poll
		}
		// Verify signature: key = SHA256(server_secret) == stored hash on IDC.
		if !verifyChannelSig(r.secret, *msg) {
			log.Printf("[channel] 丢弃签名无效的消息 id=%s", msg.ID)
			continue
		}
		// Dedup by id (at-least-once delivery).
		r.mu.Lock()
		if _, seen := r.seenIDs[msg.ID]; seen {
			r.mu.Unlock()
			_ = r.reply(msg.ID, ChannelReply{OK: true, Data: map[string]any{"duplicate": true}})
			continue
		}
		r.seenIDs[msg.ID] = time.Now()
		if len(r.seenIDs) > 1000 {
			for k, t := range r.seenIDs {
				if time.Since(t) > 15*time.Minute {
					delete(r.seenIDs, k)
				}
			}
		}
		r.mu.Unlock()

		reply := ChannelReply{OK: true}
		if r.dispatcher != nil {
			data, err := r.dispatcher.Dispatch(msg.Type, msg.Payload)
			if err != nil {
				reply = ChannelReply{OK: false, Error: err.Error()}
			} else {
				reply.Data = data
			}
		}
		if err := r.reply(msg.ID, reply); err != nil {
			log.Printf("[channel] 回执失败 id=%s: %v", msg.ID, err)
		}
	}
}

func (r *Reporter) pollOnce() (*ChannelMessage, error) {
	r.mu.RLock()
	tok, chURL := r.token, r.channelURL
	r.mu.RUnlock()
	if chURL == "" {
		chURL = "/api/server/channel"
	}
	req, err := http.NewRequest(http.MethodGet, r.idcURL+chURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := r.channelClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		_ = r.Login()
		return nil, fmt.Errorf("令牌过期，已重登")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	var out struct {
		Message *ChannelMessage `json:"message"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	if out.Message != nil && out.Message.ID == "" {
		return nil, nil
	}
	return out.Message, nil
}

func (r *Reporter) reply(id string, reply ChannelReply) error {
	r.mu.RLock()
	tok := r.token
	r.mu.RUnlock()
	body, _ := json.Marshal(map[string]any{"id": id, "ok": reply.OK, "data": reply.Data, "error": reply.Error})
	req, err := http.NewRequest(http.MethodPost, r.idcURL+"/api/server/channel/reply", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := r.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("回执 HTTP %d", resp.StatusCode)
	}
	return nil
}

// verifyChannelSig verifies an inbound message signature (exported for tests).
func verifyChannelSig(secret string, m ChannelMessage) bool {
	payload, _ := json.Marshal(m.Payload)
	body := m.ID + "\n" + m.Type + "\n" + fmt.Sprintf("%d", m.TS) + "\n" + authkit.Hash(string(payload))
	return subtle.ConstantTimeCompare([]byte(authkit.Sign(authkit.Hash(secret), body)), []byte(m.Sig)) == 1
}

func minDuration(a, b time.Duration) time.Duration {
	if a < b {
		return a
	}
	return b
}
