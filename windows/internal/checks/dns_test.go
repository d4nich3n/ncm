package checks

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"strconv"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
	"ncm/internal/database"
)

func TestNativeDNS(t *testing.T) {
	for _, tcpFallback := range []bool{false, true} {
		t.Run(strconv.FormatBool(tcpFallback), func(t *testing.T) {
			tcp, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer tcp.Close()
			port := tcp.Addr().(*net.TCPAddr).Port
			udp, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: port})
			if err != nil {
				t.Fatal(err)
			}
			defer udp.Close()
			reply := func(b []byte, truncated bool) []byte {
				var req dnsmessage.Message
				if req.Unpack(b) != nil || len(req.Questions) != 1 {
					return nil
				}
				q := req.Questions[0]
				r := dnsmessage.Message{Header: dnsmessage.Header{ID: req.ID, Response: true, Truncated: truncated}, Questions: req.Questions}
				if !truncated {
					r.Answers = []dnsmessage.Resource{{Header: dnsmessage.ResourceHeader{Name: q.Name, Class: dnsmessage.ClassINET, TTL: 30}, Body: &dnsmessage.AResource{A: [4]byte{192, 0, 2, 1}}}}
				}
				p, _ := r.Pack()
				return p
			}
			go func() {
				buf := make([]byte, 65535)
				for {
					n, addr, e := udp.ReadFromUDP(buf)
					if e != nil {
						return
					}
					p := reply(buf[:n], tcpFallback)
					if p != nil {
						_, _ = udp.WriteToUDP(p, addr)
					}
				}
			}()
			go func() {
				for {
					c, e := tcp.Accept()
					if e != nil {
						return
					}
					func() {
						defer c.Close()
						_ = c.SetDeadline(time.Now().Add(time.Second))
						var h [2]byte
						if _, e = io.ReadFull(c, h[:]); e != nil {
							return
						}
						b := make([]byte, binary.BigEndian.Uint16(h[:]))
						if _, e = io.ReadFull(c, b); e != nil {
							return
						}
						p := reply(b, false)
						binary.BigEndian.PutUint16(h[:], uint16(len(p)))
						_, _ = c.Write(append(h[:], p...))
					}()
				}
			}()
			m := database.Monitor{Host: "127.0.0.1", Port: port, TimeoutSeconds: 2}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			o := options{DNSName: "example.test", DNSType: "A", DNSExpected: "192.0.2.1"}
			if err := checkDNS(ctx, m, o); err != nil {
				t.Fatal(err)
			}
			o.DNSExpected = "192.0.2.2"
			if err := checkDNS(ctx, m, o); err == nil {
				t.Fatal("expected DNS mismatch")
			}
		})
	}
}
