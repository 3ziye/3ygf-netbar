package boot

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func buildDHCPReq(msgType byte, arch uint16, vendor, user string, giaddr net.IP) []byte {
	b := make([]byte, 240)
	b[0] = 1 // BOOTREQUEST
	b[1] = 1 // Ethernet
	b[2] = 6 // hlen
	copy(b[4:8], []byte{0x12, 0x34, 0x56, 0x78})
	binary.BigEndian.PutUint16(b[10:12], 0) // flags
	if giaddr != nil {
		copy(b[24:28], giaddr.To4())
	}
	copy(b[28:34], []byte{0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff})
	binary.BigEndian.PutUint32(b[236:240], dhcpMagic)
	add := func(code byte, val []byte) {
		b = append(b, code, byte(len(val)))
		b = append(b, val...)
	}
	add(53, []byte{msgType})
	add(60, []byte(vendor))
	if user != "" {
		add(77, []byte(user))
	}
	if arch != 0xffff {
		ab := make([]byte, 2)
		binary.BigEndian.PutUint16(ab, arch)
		add(93, ab)
	}
	add(97, []byte{0x00, 0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88, 0x99, 0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff, 0x00})
	b = append(b, 255)
	return b
}

func dhcpOptions(t *testing.T, pkt []byte) map[byte][]byte {
	t.Helper()
	if len(pkt) < 240 || binary.BigEndian.Uint32(pkt[236:240]) != dhcpMagic {
		t.Fatalf("not a DHCP packet")
	}
	out := map[byte][]byte{}
	for i := 240; i < len(pkt); {
		code := pkt[i]
		i++
		if code == 0 {
			continue
		}
		if code == 255 {
			break
		}
		l := int(pkt[i])
		i++
		if i+l > len(pkt) {
			t.Fatalf("truncated option %d", code)
		}
		out[code] = append([]byte(nil), pkt[i:i+l]...)
		i += l
	}
	return out
}

func TestProxyDHCPFirmwareAndScript(t *testing.T) {
	s := New(Config{
		BootDir:  t.TempDir(),
		ServerIP: "192.168.10.1",
		HTTPBase: "http://192.168.10.1:22005",
	})
	s.logf = t.Logf

	// Legacy BIOS PXE discover -> firmware over TFTP.
	pkt := buildDHCPReq(1, 0, "PXEClient:Arch:00000:UNDI:002001", "", nil)
	reply, dst := s.handleDHCPPacket(pkt, &net.UDPAddr{IP: net.IPv4zero, Port: 68})
	if reply == nil {
		t.Fatal("expected ProxyDHCP reply")
	}
	if dst.String() != "255.255.255.255:68" {
		t.Fatalf("destination = %s, want broadcast:68", dst)
	}
	if reply[0] != 2 {
		t.Fatalf("op = %d", reply[0])
	}
	opts := dhcpOptions(t, reply)
	if opts[53][0] != 2 {
		t.Fatalf("DHCP message type = %d, want OFFER(2)", opts[53][0])
	}
	if string(opts[60]) != "PXEClient" {
		t.Fatalf("option 60 = %q", opts[60])
	}
	if string(opts[66]) != "192.168.10.1" || string(opts[67]) != "undionly.kpxe" {
		t.Fatalf("option 66/67 = %q/%q", opts[66], opts[67])
	}
	if got := string(bytes.TrimRight(reply[108:236], "\x00")); got != "undionly.kpxe" {
		t.Fatalf("file field = %q", got)
	}
	if !bytes.Equal(opts[54], []byte{192, 168, 10, 1}) {
		t.Fatalf("option 54 = %v", opts[54])
	}
	if !bytes.Equal(opts[43], []byte{6, 1, 8}) {
		t.Fatalf("option 43 = %v", opts[43])
	}

	// x64 UEFI PXE -> EFI firmware.
	pkt = buildDHCPReq(1, 7, "PXEClient:Arch:00007:UNDI:003016", "", nil)
	reply, _ = s.handleDHCPPacket(pkt, &net.UDPAddr{IP: net.IPv4zero, Port: 68})
	if reply == nil {
		t.Fatal("expected EFI reply")
	}
	if got := string(dhcpOptions(t, reply)[67]); got != "ipxe.efi" {
		t.Fatalf("EFI bootfile = %q", got)
	}

	// iPXE user-class -> HTTP boot script URL.
	pkt = buildDHCPReq(3, 7, "PXEClient:Arch:00007:UNDI:003016", "iPXE", nil)
	reply, dst = s.handleDHCPPacket(pkt, &net.UDPAddr{IP: net.IPv4zero, Port: 68})
	if reply == nil {
		t.Fatal("expected iPXE reply")
	}
	opts = dhcpOptions(t, reply)
	if opts[53][0] != 5 {
		t.Fatalf("DHCP ACK message type = %d", opts[53][0])
	}
	bootURL := string(opts[67])
	if !strings.HasPrefix(bootURL, "http://192.168.10.1:22005/boot/script?") {
		t.Fatalf("iPXE bootfile = %q", bootURL)
	}
	u, err := url.Parse(bootURL)
	if err != nil {
		t.Fatalf("parse boot url: %v", err)
	}
	if u.Query().Get("mac") != "aa:bb:cc:dd:ee:ff" || u.Query().Get("arch") != "7" {
		t.Fatalf("script query = %v", u.Query())
	}
	if got := string(bytes.TrimRight(reply[108:236], "\x00")); got != "" {
		t.Fatalf("iPXE file field should be empty, got %q", got)
	}
	_ = dst

	// Non-PXE clients are ignored so normal DHCP keeps working.
	pkt = buildDHCPReq(1, 0, "MSFT 5.0", "", nil)
	if reply, _ := s.handleDHCPPacket(pkt, &net.UDPAddr{IP: net.IPv4zero, Port: 68}); reply != nil {
		t.Fatalf("non-PXE client got a reply")
	}

	// Relay (giaddr) responses go back to the relay on port 67.
	pkt = buildDHCPReq(1, 0, "PXEClient", "", net.IPv4(10, 0, 0, 2))
	reply, dst = s.handleDHCPPacket(pkt, &net.UDPAddr{IP: net.IPv4(10, 0, 0, 5), Port: 67})
	if reply == nil || dst.String() != "10.0.0.2:67" {
		t.Fatalf("relay reply=%v dst=%v", reply != nil, dst)
	}
}

func TestBootScriptAndFirmwareHTTP(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "machines.json"), []byte(`{"aa:bb:cc:dd:ee:ff":"A01"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	fwBIOS := []byte("BIOS-FIRMWARE")
	fwEFI := []byte("EFI-FIRMWARE")
	if err := os.WriteFile(filepath.Join(dir, "undionly.kpxe"), fwBIOS, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ipxe.efi"), fwEFI, 0o644); err != nil {
		t.Fatal(err)
	}
	s := New(Config{
		BootDir:         dir,
		ServerIP:        "192.168.10.1",
		IQN:             "iqn.2024-01.netbar:diskless",
		IscsiPort:       3261,
		InitiatorPrefix: "iqn.2024-01.netbar:",
		CHAPUser:        "netbar",
		CHAPSecret:      "s3cr3t",
	})
	mux := http.NewServeMux()
	s.Register(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	body := getBody(t, srv.URL+"/boot/script?mac=aa:bb:cc:dd:ee:ff&arch=7")
	for _, want := range []string{
		"#!ipxe",
		"set initiator-iqn iqn.2024-01.netbar:A01",
		"set username netbar",
		"set password s3cr3t",
		"sanboot --no-describe iscsi:192.168.10.1::3261:0:iqn.2024-01.netbar:diskless",
		"dhcp || goto retry",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("boot script missing %q:\n%s", want, body)
		}
	}
	body = getBody(t, srv.URL+"/boot/script?machine_id=X99")
	if !strings.Contains(body, "set initiator-iqn iqn.2024-01.netbar:X99") {
		t.Fatalf("explicit machine_id not used:\n%s", body)
	}
	body = getBody(t, srv.URL+"/boot/script?mac=11:22:33:44:55:66")
	if !strings.Contains(body, "set initiator-iqn iqn.2024-01.netbar:PXE-112233445566") {
		t.Fatalf("unmapped MAC fallback wrong:\n%s", body)
	}

	if got := getBody(t, srv.URL+"/boot/undionly.kpxe"); got != string(fwBIOS) {
		t.Fatalf("HTTP BIOS firmware = %q", got)
	}
	if got := getBody(t, srv.URL+"/boot/ipxe.efi"); got != string(fwEFI) {
		t.Fatalf("HTTP EFI firmware = %q", got)
	}
	resp, err := http.Get(srv.URL + "/boot/other.bin")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown firmware status = %d", resp.StatusCode)
	}
	_ = os.Remove(filepath.Join(dir, "ipxe.efi"))
	resp, err = http.Get(srv.URL + "/boot/ipxe.efi")
	if err != nil {
		t.Fatal(err)
	}
	msg, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound || !strings.Contains(string(msg), "固件") {
		t.Fatalf("missing firmware status=%d body=%q", resp.StatusCode, msg)
	}
}

func getBody(t *testing.T, u string) string {
	t.Helper()
	resp, err := http.Get(u)
	if err != nil {
		t.Fatalf("GET %s: %v", u, err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read %s: %v", u, err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s status=%d body=%s", u, resp.StatusCode, b)
	}
	return string(b)
}

func TestTFTPRRQWithOptions(t *testing.T) {
	dir := t.TempDir()
	payload := make([]byte, 3000)
	for i := range payload {
		payload[i] = byte(i * 7)
	}
	if err := os.WriteFile(filepath.Join(dir, "ipxe.efi"), payload, 0o644); err != nil {
		t.Fatal(err)
	}
	s := New(Config{BootDir: dir})
	s.logf = t.Logf
	pc, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.serveTFTPConn(ctx, pc)
	serverAddr := pc.LocalAddr().(*net.UDPAddr)

	client, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	rrq := []byte{0, tftpRRQ}
	rrq = append(rrq, []byte("ipxe.efi\x00octet\x00blksize\x001024\x00tsize\x000\x00")...)
	if _, err := client.WriteToUDP(rrq, serverAddr); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 2048)
	readPkt := func() ([]byte, *net.UDPAddr) {
		t.Helper()
		_ = client.SetReadDeadline(time.Now().Add(3 * time.Second))
		n, from, err := client.ReadFromUDP(buf)
		if err != nil {
			t.Fatalf("read tftp: %v", err)
		}
		if from.IP.Equal(net.IPv4(127, 0, 0, 1)) && from.Port == serverAddr.Port {
			t.Fatalf("server replied from listening port instead of a fresh TID")
		}
		return append([]byte(nil), buf[:n]...), from
	}
	pkt, from := readPkt()
	if binary.BigEndian.Uint16(pkt[:2]) != tftpOACK {
		t.Fatalf("expected OACK, opcode=%d", binary.BigEndian.Uint16(pkt[:2]))
	}
	opts := splitNull(pkt[2:])
	gotOpts := map[string]string{}
	for i := 0; i+1 < len(opts); i += 2 {
		gotOpts[opts[i]] = opts[i+1]
	}
	if gotOpts["blksize"] != "1024" || gotOpts["tsize"] != "3000" {
		t.Fatalf("OACK options = %v", gotOpts)
	}
	ack := func(block uint16) {
		t.Helper()
		p := make([]byte, 4)
		binary.BigEndian.PutUint16(p[0:2], tftpAck)
		binary.BigEndian.PutUint16(p[2:4], block)
		if _, err := client.WriteToUDP(p, from); err != nil {
			t.Fatalf("send ack: %v", err)
		}
	}
	ack(0)
	var got []byte
	wantBlock := uint16(1)
	for {
		pkt, from = readPkt()
		if binary.BigEndian.Uint16(pkt[:2]) != tftpData {
			t.Fatalf("expected DATA, opcode=%d", binary.BigEndian.Uint16(pkt[:2]))
		}
		block := binary.BigEndian.Uint16(pkt[2:4])
		if block != wantBlock {
			t.Fatalf("block = %d, want %d", block, wantBlock)
		}
		got = append(got, pkt[4:]...)
		ack(block)
		if len(pkt)-4 < 1024 {
			break
		}
		wantBlock++
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("reassembled firmware mismatch: got %d bytes, want %d", len(got), len(payload))
	}

	// Missing file -> TFTP ERROR code 1.
	bad := []byte{0, tftpRRQ}
	bad = append(bad, []byte("missing.efi\x00octet\x00")...)
	if _, err := client.WriteToUDP(bad, serverAddr); err != nil {
		t.Fatal(err)
	}
	_ = client.SetReadDeadline(time.Now().Add(3 * time.Second))
	n, _, err := client.ReadFromUDP(buf)
	if err != nil {
		t.Fatalf("read tftp error: %v", err)
	}
	if n < 4 || binary.BigEndian.Uint16(buf[:2]) != tftpError || binary.BigEndian.Uint16(buf[2:4]) != 1 {
		t.Fatalf("expected TFTP ERROR 1, got %x", buf[:n])
	}
}
