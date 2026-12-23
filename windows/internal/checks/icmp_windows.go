//go:build windows

package checks

import (
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"ncm/internal/database"
)

var (
	iphlpapi    = windows.NewLazySystemDLL("iphlpapi.dll")
	icmpCreate  = iphlpapi.NewProc("IcmpCreateFile")
	icmp6Create = iphlpapi.NewProc("Icmp6CreateFile")
	icmpClose   = iphlpapi.NewProc("IcmpCloseHandle")
	icmpSend    = iphlpapi.NewProc("IcmpSendEcho")
	icmp6Send   = iphlpapi.NewProc("Icmp6SendEcho2")
)

func validateICMP() error {
	for _, proc := range []*windows.LazyProc{icmpCreate, icmp6Create, icmpClose, icmpSend, icmp6Send} {
		if err := proc.Find(); err != nil {
			return fmt.Errorf("Windows ICMP API: %w", err)
		}
	}
	return nil
}

func checkICMP(ctx context.Context, m database.Monitor) error {
	if !validHost(m.Host) {
		return fmt.Errorf("CONFIG: invalid ICMP host")
	}
	ip := net.ParseIP(m.Host)
	if ip == nil {
		ips, err := net.DefaultResolver.LookupIPAddr(ctx, m.Host)
		if err != nil || len(ips) == 0 {
			return fmt.Errorf("PING_RESOLVE_FAILED: %v", err)
		}
		ip = ips[0].IP
	}
	timeout := time.Duration(m.TimeoutSeconds) * time.Second
	if d, ok := ctx.Deadline(); ok && time.Until(d) < timeout {
		timeout = time.Until(d)
	}
	if timeout <= 0 {
		return fmt.Errorf("PING_TIMEOUT")
	}
	ms := uint32((timeout + time.Millisecond - 1) / time.Millisecond)
	done := make(chan error, 1)
	go func() { done <- windowsPing(ip, ms) }()
	select {
	case <-ctx.Done():
		return fmt.Errorf("PING_TIMEOUT: %w", ctx.Err())
	case err := <-done:
		return err
	}
}

func windowsPing(ip net.IP, ms uint32) error {
	if err := validateICMP(); err != nil {
		return err
	}
	v4 := ip.To4()
	create := icmpCreate
	if v4 == nil {
		create = icmp6Create
	}
	h, _, e := create.Call()
	if h == uintptr(windows.InvalidHandle) {
		return fmt.Errorf("PING_EXEC_ERROR: %v", e)
	}
	defer icmpClose.Call(h)
	payload := [32]byte{0x4e, 0x43, 0x4d}
	// More than the reply structure and payload plus documented ICMP error allowance.
	reply := [1024]byte{}
	var n uintptr
	var status uint32
	if v4 != nil {
		n, _, e = icmpSend.Call(h, uintptr(binary.LittleEndian.Uint32(v4)),
			uintptr(unsafe.Pointer(&payload[0])), uintptr(len(payload)), 0,
			uintptr(unsafe.Pointer(&reply[0])), uintptr(len(reply)), uintptr(ms))
		// ICMP_ECHO_REPLY: IPv4 address followed by Status.
		status = binary.LittleEndian.Uint32(reply[4:8])
	} else {
		src := windows.RawSockaddrInet6{Family: windows.AF_INET6}
		dst := windows.RawSockaddrInet6{Family: windows.AF_INET6}
		copy(dst.Addr[:], ip.To16())
		n, _, e = icmp6Send.Call(h, 0, 0, 0,
			uintptr(unsafe.Pointer(&src)), uintptr(unsafe.Pointer(&dst)),
			uintptr(unsafe.Pointer(&payload[0])), uintptr(len(payload)), 0,
			uintptr(unsafe.Pointer(&reply[0])), uintptr(len(reply)), uintptr(ms))
		// ICMPV6_ECHO_REPLY: IPV6_ADDRESS_EX (28 bytes) followed by Status.
		status = binary.LittleEndian.Uint32(reply[28:32])
		runtime.KeepAlive(src)
		runtime.KeepAlive(dst)
	}
	runtime.KeepAlive(payload)
	runtime.KeepAlive(reply)
	if n == 0 {
		return fmt.Errorf("PING_NO_REPLY: %v", e)
	}
	if status != 0 {
		return fmt.Errorf("PING_NO_REPLY: IP status %d", status)
	}
	return nil
}
