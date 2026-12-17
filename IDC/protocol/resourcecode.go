// Resource codes: every resource, config, and patch carries a stable, readable, human-shareable code.
// The code is independent of the internal ID (which still embeds hash/version for file and version lookup). Format:
//
//	<prefix>-<8 readable chars>
//
// Fixed prefixes: GAME/APP/MOV/WEB/SKIN/I18N/OEM/THEME/LAYOUT/PATCH/CFG.
// When not set explicitly, the code is derived from kind + name (plus target for URL entries); different versions of the same resource share one code.
// When supplied explicitly, the operator's code is used (uppercase letters/digits/hyphens, easy to read aloud).
package protocol

import (
	"crypto/sha256"
	"fmt"
	"strings"
)

// ResourceCodePrefix returns the code prefix for a resource kind.
// URL entries all map to WEB, keeping game/app/movie discussions consistent.
func ResourceCodePrefix(kind ResourceKind, launchType LaunchType) string {
	if launchType == LaunchURL {
		return "WEB"
	}
	switch kind {
	case KindGame:
		return "GAME"
	case KindApp:
		return "APP"
	case KindMovie:
		return "MOV"
	case KindSkin:
		return "SKIN"
	case KindI18n:
		return "I18N"
	case KindOEM:
		return "OEM"
	case KindTheme:
		return "THEME"
	case KindLayout:
		return "LAYOUT"
	case "patch":
		return "PATCH"
	case "config":
		return "CFG"
	default:
		return strings.ToUpper(strings.ReplaceAll(string(kind), "-", "_"))
	}
}

// NewCode generates `<prefix>-<8 readable chars>`; stableKey keeps the code stable across versions of the same resource.
func NewCode(prefix, stableKey string) string {
	sum := sha256.Sum256([]byte(strings.ToUpper(strings.TrimSpace(stableKey))))
	// Drop confusing characters (0/O/I/1/L), keeping 31 readable ones.
	// Derive the base from the alphabet so adding/removing a character cannot
	// reintroduce an index-out-of-range panic when backfilling legacy rows.
	abc := "23456789ABCDEFGHJKMNPQRSTUVWXYZ"
	base := uint64(len(abc))
	var b strings.Builder
	v := uint64(0)
	for _, x := range sum[:8] {
		v = v<<8 | uint64(x)
	}
	for i := 0; i < 8; i++ {
		b.WriteByte(abc[v%base])
		v /= base
	}
	return prefix + "-" + b.String()
}

// NormalizeCode cleans and validates a resource code: trims spaces, uppercases, allows only A-Z/0-9/-.
func NormalizeCode(code string) (string, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" {
		return "", nil
	}
	if len(code) > 64 || strings.HasPrefix(code, "-") || strings.HasSuffix(code, "-") || strings.Contains(code, "--") {
		return "", fmt.Errorf("资源编号格式非法: %s", code)
	}
	for _, r := range code {
		if !(r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-') {
			return "", fmt.Errorf("资源编号仅允许大写字母/数字/连字符: %s", code)
		}
	}
	return code, nil
}

// ResourceCodeKind is used to backfill legacy records: derives a stable code from kind/launchType/name/target.
func ResourceCode(kind ResourceKind, launchType LaunchType, name, target string) string {
	key := strings.TrimSpace(name)
	if launchType == LaunchURL && strings.TrimSpace(target) != "" {
		key = strings.TrimSpace(target)
	}
	return NewCode(ResourceCodePrefix(kind, launchType), string(kind)+"|"+key)
}
