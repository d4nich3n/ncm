#!/usr/bin/env python3
"""Local-only service fixtures for NCM Step 03. No third-party packages."""
import argparse
import http.server
import socketserver
import ssl
import struct
import threading

HOST = "127.0.0.1"


class TCPHandler(socketserver.BaseRequestHandler):
    def handle(self):
        self.request.settimeout(3)
        while True:
            try:
                data = self.request.recv(4096)
                if not data:
                    return
                # Deliberately divide echo to test TCP reassembly.
                cut = len(data) // 2
                self.request.sendall(data[:cut])
                self.request.sendall(data[cut:])
            except (OSError, TimeoutError):
                return


class UDPHandler(socketserver.BaseRequestHandler):
    def handle(self):
        data, sock = self.request
        sock.sendto(data, self.client_address)


class HTTPHandler(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path != "/health":
            self.send_error(404)
            return
        self.reply(b'{"status":"ok"}')

    def do_POST(self):
        if self.path != "/echo":
            self.send_error(404)
            return
        try:
            length = int(self.headers.get("Content-Length", "0"))
        except ValueError:
            self.send_error(400)
            return
        if not 0 <= length <= 65536:
            self.send_error(413)
            return
        self.connection.settimeout(3)
        self.reply(self.rfile.read(length))

    def reply(self, body):
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *args):
        pass


class DNSHandler(socketserver.BaseRequestHandler):
    def handle(self):
        packet, sock = self.request
        if len(packet) < 17:
            return
        try:
            ident, flags, qd, _, _, _ = struct.unpack("!HHHHHH", packet[:12])
            if qd != 1 or flags & 0x8000:
                return
            pos, labels = 12, []
            while pos < len(packet):
                n = packet[pos]
                pos += 1
                if n == 0:
                    break
                if n > 63 or pos + n > len(packet):
                    return
                labels.append(packet[pos:pos+n].lower())
                pos += n
            if pos + 4 > len(packet):
                return
            qtype, qclass = struct.unpack("!HH", packet[pos:pos+4])
            question = packet[12:pos+4]
            match = labels == [b"ncm", b"test"] and qtype == 1 and qclass == 1
            status = 0 if match else 3
            header = struct.pack("!HHHHHH", ident, 0x8080 | (flags & 0x0100) | status,
                                 1, int(match), 0, 0)
            answer = (b"\xc0\x0c" + struct.pack("!HHIH", 1, 1, 30, 4) +
                      bytes([127, 0, 0, 1])) if match else b""
            sock.sendto(header + question + answer, self.client_address)
        except (ValueError, struct.error, OSError):
            return


class ReusableTCP(socketserver.ThreadingTCPServer):
    allow_reuse_address = True
    daemon_threads = True


class ReusableUDP(socketserver.ThreadingUDPServer):
    allow_reuse_address = True
    daemon_threads = True


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--tls-cert")
    parser.add_argument("--tls-key")
    args = parser.parse_args()
    if bool(args.tls_cert) != bool(args.tls_key):
        parser.error("provide both --tls-cert and --tls-key")
    servers = []
    try:
        servers.append(ReusableTCP((HOST, 18082), TCPHandler))
        servers.append(ReusableUDP((HOST, 18083), UDPHandler))
        servers.append(http.server.ThreadingHTTPServer((HOST, 18084), HTTPHandler))
        servers.append(ReusableUDP((HOST, 18053), DNSHandler))
        if args.tls_cert:
            srv = http.server.ThreadingHTTPServer((HOST, 18443), HTTPHandler)
            servers.append(srv)
            ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
            ctx.minimum_version = ssl.TLSVersion.TLSv1_2
            ctx.load_cert_chain(args.tls_cert, args.tls_key)
            srv.socket = ctx.wrap_socket(srv.socket, server_side=True)
        for server in servers:
            threading.Thread(target=server.serve_forever, daemon=True).start()
            print("Listening:", server.server_address, flush=True)
        print("Ctrl+C to stop all lab services.", flush=True)
        threading.Event().wait()
    except KeyboardInterrupt:
        pass
    finally:
        for server in servers:
            server.server_close()


if __name__ == "__main__":
    main()
