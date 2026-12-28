package protocol

import "testing"

func TestNormalizePlatform(t *testing.T) {
	cases := map[string]Platform{
		"windows": PlatformWindows,
		"Win":     PlatformWindows,
		" WIN32 ": PlatformWindows,
		"win64":   PlatformWindows,
		"linux":   PlatformLinux,
		"LINUX":   PlatformLinux,
		"mac":     PlatformMac,
		"macOS":   PlatformMac,
		"darwin":  PlatformMac,
		"osx":     PlatformMac,
		"":        "",
		"beos":    "",
	}
	for in, want := range cases {
		if got := NormalizePlatform(in); got != want {
			t.Fatalf("NormalizePlatform(%q) = %q, want %q", in, got, want)
		}
	}
}
