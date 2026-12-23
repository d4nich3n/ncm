package checks

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strings"

	"golang.org/x/net/dns/dnsmessage"
	"ncm/internal/database"
)

// Query the configured DNS server and port directly. No OS-specific command,
// host-file shortcut or external resolver substitution.
func queryDNS(ctx context.Context, m database.Monitor, o options) ([]string, error) {
	name, err := dnsmessage.NewName(strings.TrimSuffix(o.DNSName, ".") + ".")
	if err != nil {
		return nil, fmt.Errorf("DNS_INVALID_NAME: %w", err)
	}
	types := map[string]dnsmessage.Type{"A": dnsmessage.TypeA, "AAAA": dnsmessage.TypeAAAA, "CNAME": dnsmessage.TypeCNAME, "MX": dnsmessage.TypeMX, "NS": dnsmessage.TypeNS, "TXT": dnsmessage.TypeTXT}
	typ, ok := types[o.DNSType]
	if !ok {
		return nil, fmt.Errorf("DNS_INVALID_TYPE")
	}
	var id [2]byte
	if _, err = rand.Read(id[:]); err != nil {
		return nil, err
	}
	q := dnsmessage.Message{Header: dnsmessage.Header{ID: binary.BigEndian.Uint16(id[:]), RecursionDesired: true}, Questions: []dnsmessage.Question{{Name: name, Type: typ, Class: dnsmessage.ClassINET}}}
	packet, err := q.Pack()
	if err != nil {
		return nil, err
	}
	exchange := func(network string) (dnsmessage.Message, error) {
		var r dnsmessage.Message
		c, closeConn, e := dial(ctx, network, endpoint(m))
		if e != nil {
			return r, e
		}
		defer closeConn()
		if network == "tcp" {
			frame := make([]byte, len(packet)+2)
			binary.BigEndian.PutUint16(frame, uint16(len(packet)))
			copy(frame[2:], packet)
			if e = writePacket(c, frame); e != nil {
				return r, e
			}
		} else if e = writePacket(c, packet); e != nil {
			return r, e
		}
		buf := make([]byte, 65535)
		var n int
		if network == "tcp" {
			var h [2]byte
			if _, e = io.ReadFull(c, h[:]); e != nil {
				return r, e
			}
			n = int(binary.BigEndian.Uint16(h[:]))
			if _, e = io.ReadFull(c, buf[:n]); e != nil {
				return r, e
			}
		} else {
			n, e = c.Read(buf)
			if e != nil {
				return r, e
			}
		}
		// A truncated UDP message can end inside an RR; inspect its header first.
		if n < 12 || binary.BigEndian.Uint16(buf[:2]) != q.ID || buf[2]&0x80 == 0 {
			return r, fmt.Errorf("invalid DNS response header")
		}
		if network == "udp" && buf[2]&0x02 != 0 {
			r.Header.Truncated = true
			return r, nil
		}
		if e = r.Unpack(buf[:n]); e != nil {
			return r, e
		}
		if r.ID != q.ID || !r.Response || r.OpCode != 0 || len(r.Questions) != 1 ||
			!strings.EqualFold(r.Questions[0].Name.String(), name.String()) || r.Questions[0].Type != typ || r.Questions[0].Class != dnsmessage.ClassINET {
			return r, fmt.Errorf("DNS response does not match question")
		}
		return r, nil
	}
	r, err := exchange("udp")
	if err == nil && r.Truncated {
		r, err = exchange("tcp")
	}
	if err != nil {
		return nil, fmt.Errorf("DNS_QUERY_FAILED: %w", err)
	}
	if r.Truncated || r.RCode != dnsmessage.RCodeSuccess {
		return nil, fmt.Errorf("DNS_RESPONSE_ERROR: %s", r.RCode)
	}
	// Restrict answer records to the queried name or its CNAME chain.
	allowed := map[string]bool{strings.ToLower(name.String()): true}
	for i := 0; i < len(r.Answers); i++ {
		changed := false
		for _, rr := range r.Answers {
			if c, ok := rr.Body.(*dnsmessage.CNAMEResource); ok && rr.Header.Class == dnsmessage.ClassINET && allowed[strings.ToLower(rr.Header.Name.String())] {
				k := strings.ToLower(c.CNAME.String())
				if !allowed[k] {
					allowed[k] = true
					changed = true
				}
			}
		}
		if !changed {
			break
		}
	}
	var answers []string
	for _, rr := range r.Answers {
		if rr.Header.Type != typ || rr.Header.Class != dnsmessage.ClassINET || !allowed[strings.ToLower(rr.Header.Name.String())] {
			continue
		}
		switch v := rr.Body.(type) {
		case *dnsmessage.AResource:
			answers = append(answers, net.IP(v.A[:]).String())
		case *dnsmessage.AAAAResource:
			answers = append(answers, net.IP(v.AAAA[:]).String())
		case *dnsmessage.CNAMEResource:
			answers = append(answers, v.CNAME.String())
		case *dnsmessage.MXResource:
			answers = append(answers, v.MX.String())
		case *dnsmessage.NSResource:
			answers = append(answers, v.NS.String())
		case *dnsmessage.TXTResource:
			answers = append(answers, strings.Join(v.TXT, ""))
		}
	}
	if len(answers) == 0 {
		return nil, fmt.Errorf("DNS_NO_ANSWER")
	}
	return answers, nil
}
