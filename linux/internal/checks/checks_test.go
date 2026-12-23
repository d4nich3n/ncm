package checks

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"ncm/internal/database"
)

func tcpFixture(t *testing.T, serve func(net.Conn)) (string, int) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil { t.Fatal(err) }
	t.Cleanup(func() { l.Close() })
	go func() {
		conn, err := l.Accept()
		if err != nil { return }
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(3*time.Second))
		serve(conn)
	}()
	host, p, _ := net.SplitHostPort(l.Addr().String())
	port, _ := strconv.Atoi(p)
	return host, port
}

func tryCheck(t *testing.T, m database.Monitor, wantOK bool) {
	t.Helper()
	m.TimeoutSeconds = 2
	if err := Validate(m); err != nil {
		t.Fatalf("invalid fixture: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err := Check(ctx, m)
	if (err == nil) != wantOK { t.Fatalf("check %s result: %v (want success %v)", m.Type, err, wantOK) }
}

func TestTCPEchoFragmented(t *testing.T) {
	host, port := tcpFixture(t, func(c net.Conn) {
		b := make([]byte, 6)
		if _, err := io.ReadFull(c, b); err != nil || string(b) != "PING\r\n" { return }
		_, _ = c.Write(b[:2])
		time.Sleep(10*time.Millisecond)
		_, _ = c.Write(b[2:])
	})
	tryCheck(t, database.Monitor{Type:"tcp_request", Host:host, Port:port,
		OptionsJSON:`{"payload":"PING","send_terminator":"crlf","expected":"PING","match":"exact","response_mode":"delimiter","response_delimiter":"\r\n"}`}, true)
}

func TestTCPMismatch(t *testing.T) {
	host, port := tcpFixture(t, func(c net.Conn) {
		b := make([]byte, 2)
		_, _ = io.ReadFull(c,b)
		_, _ = c.Write([]byte{0x03,0x04})
	})
	tryCheck(t, database.Monitor{Type:"tcp_request", Host:host, Port:port,
		OptionsJSON:`{"payload":"0102","payload_format":"hex","expected":"0102","expected_format":"hex","match":"exact"}`}, false)
}

func TestUDPEcho(t *testing.T) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil { t.Fatal(err) }
	defer pc.Close()
	_ = pc.SetDeadline(time.Now().Add(3*time.Second))
	go func() {
		b := make([]byte, 64)
		n, addr, err := pc.ReadFrom(b)
		if err == nil { _, _ = pc.WriteTo(b[:n], addr) }
	}()
	host, p, _ := net.SplitHostPort(pc.LocalAddr().String())
	port, _ := strconv.Atoi(p)
	tryCheck(t, database.Monitor{Type:"udp_request", Host:host, Port:port,
		OptionsJSON:`{"payload":"00 ff 10","payload_format":"hex","expected":"00 ff 10","expected_format":"hex"}`}, true)
}

func TestHTTP(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/error" { w.WriteHeader(503); return }
		if r.Method == "POST" {
			body, _ := io.ReadAll(r.Body)
			if string(body) != "PING" || r.Header.Get("Content-Type") != "text/plain" {
				w.WriteHeader(400); return
			}
		}
		fmt.Fprint(w,"PONG")
	}))
	defer s.Close()
	tryCheck(t, database.Monitor{Type:"http",Host:s.URL}, true)
	tryCheck(t, database.Monitor{Type:"http",Host:s.URL+"/error"}, false)
	tryCheck(t, database.Monitor{Type:"http_content",Host:s.URL,
		OptionsJSON:`{"expected":"PONG","match":"exact"}`},true)
	tryCheck(t, database.Monitor{Type:"http_request",Host:s.URL,
		OptionsJSON:`{"method":"POST","payload":"PING","headers":{"Content-Type":"text/plain"},"expected":"^PONG$","match":"regex","status_codes":[200]}`},true)
}

func TestTLSAndHTTPS(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request){ fmt.Fprint(w,"OK") }))
	defer s.Close()
	path := filepath.Join(t.TempDir(), "ca.pem")
	cert := s.Certificate()
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type:"CERTIFICATE",Bytes:cert.Raw}),0600); err != nil { t.Fatal(err) }
	if _, err := x509.ParseCertificate(cert.Raw); err != nil { t.Fatal(err) }
	opt := fmt.Sprintf(`{"ca_file":%q,"tls_min_days":0}`, path)
	host, p, _ := net.SplitHostPort(strings.TrimPrefix(s.URL,"https://"))
	port, _ := strconv.Atoi(p)
	tryCheck(t, database.Monitor{Type:"tls",Host:host,Port:port,OptionsJSON:opt},true)
	tryCheck(t, database.Monitor{Type:"http",Host:s.URL,OptionsJSON:opt},true)
}

func TestDNSParsing(t *testing.T) {
	base := ";; ->>HEADER<<- opcode: QUERY, status: NOERROR, id: 7\n"
	a, err := parseDNSAnswers(base+"example.test. 60 IN A 192.0.2.1\n","A")
	if err != nil || len(a)!=1 || a[0]!="192.0.2.1" { t.Fatalf("%v %v",a,err) }
	txt, err := parseDNSAnswers(base+`example.test. 60 IN TXT "a b" "c\032d"`, "TXT")
	if err != nil || len(txt)!=1 || txt[0]!="a bc d" { t.Fatalf("%v %v",txt,err) }
	if _,err := parseDNSAnswers(strings.Replace(base,"NOERROR","NXDOMAIN",1),"A"); err==nil {t.Fatal("NXDOMAIN passed")}
}

func TestMQTTFixture(t *testing.T) {
	host,port := tcpFixture(t,func(c net.Conn){
		h,b,err := readMQTTPacket(c)
		if err!=nil || h!=0x10 || len(b)<10 {return}
		if mqttPacket(c,0x20,[]byte{0,0})!=nil {return}
		h,b,err=readMQTTPacket(c)
		if err!=nil || h!=0x82 || len(b)<5 {return}
		if mqttPacket(c,0x90,[]byte{0,1,0})!=nil {return}
		h,b,err=readMQTTPacket(c)
		if err!=nil || h!=0x30 {return}
		_ = mqttPacket(c,0x30,b)
	})
	tryCheck(t,database.Monitor{Type:"mqtt",Host:host,Port:port,OptionsJSON:`{"mqtt_topic_prefix":"ncm/lab"}`},true)
	var buffer bytes.Buffer
	payload := make([]byte, 300)
	if err := mqttPacket(&buffer, 0x30,payload); err!=nil {t.Fatal(err)}
	h,body,err := readMQTTPacket(&buffer)
	if err!=nil || h!=0x30 || !bytes.Equal(body,payload) {t.Fatal("MQTT packet round trip")}
}

func TestConfigValidation(t *testing.T) {
	for _, m := range []database.Monitor{
		{Type:"tcp_request",Host:"127.0.0.1",Port:80,OptionsJSON:`{"payload":"xx","payload_format":"hex","expected":"OK"}`},
		{Type:"tcp_request",Host:"127.0.0.1",Port:80,OptionsJSON:`{"payload":"PING","expected":"OK","match":"contains"}`},
		{Type:"http",Host:"file:///tmp/x"},
		{Type:"tcp",Host:"-bad",Port:80},
		{Type:"mqtt",Host:"127.0.0.1",Port:1883,OptionsJSON:`{"mqtt_topic_prefix":"ncm/#"}`},
	} {
		if err:=Validate(m); err==nil { t.Fatalf("invalid config accepted: %s",m.Type) }
	}
}
