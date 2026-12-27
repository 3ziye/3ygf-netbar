package iscsi

import (
	"crypto/md5"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
)

func decodeBinary(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, errors.New("empty binary value")
	}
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
	if b, err := base64.RawStdEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return nil, errors.New("binary value is neither hex nor base64")
}

// verifyCHAP checks CHAP_R = MD5(CHAP_I || secret || CHAP_C) (CHAP with MD5,
// algorithm 5 per RFC 7143 section 12.1.3 / RFC 1994).
func verifyCHAP(user, response string, chapI byte, chapC []byte, wantUser, secret string) bool {
	if wantUser != "" && user != wantUser {
		return false
	}
	got, err := decodeBinary(response)
	if err != nil {
		return false
	}
	h := md5.New()
	_, _ = h.Write([]byte{chapI})
	_, _ = h.Write([]byte(secret))
	_, _ = h.Write(chapC)
	sum := h.Sum(nil)
	return subtle.ConstantTimeCompare(sum, got) == 1
}

// chapResponse builds the expected CHAP_R (used by tests and clients).
func chapResponse(chapI byte, secret string, chapC []byte) []byte {
	h := md5.New()
	_, _ = h.Write([]byte{chapI})
	_, _ = h.Write([]byte(secret))
	_, _ = h.Write(chapC)
	return h.Sum(nil)
}
