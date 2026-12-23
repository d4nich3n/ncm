# NOC Connectivity Monitor — Step 03
Version 0.3.0 | Linux Ubuntu 24.04 | Go 1.22+ | Agentless

## Scope
Step 03 adds connectivity checks to the monitoring engine, not the dashboard or sound alert. All probes originate from the NCM server. The Step 02 engine, concurrency limit, failure/recovery threshold, RAM last-result state and incident-only history are retained. Configuration is still via SQLite and changes require service restart. Only one NCM instance may use a given database. Do not expose the unauthenticated web interface outside localhost; use an SSH tunnel if necessary.

## Monitoring methods and target format
| Type column | Host column | Port column | Function |
|---|---|---|---|
| icmp | IP/hostname | 0 | Linux ping, one ICMP echo |
| tcp | IP/hostname | 1–65535 | TCP connect without sending application bytes |
| tcp_request | IP/hostname | 1–65535 | Send custom bytes, read a TCP frame, validate expected |
| udp_request | IP/hostname | 1–65535 | Send datagram and validate one response datagram |
| http | HTTP or HTTPS URL | 0 | HTTP status |
| http_content | HTTP or HTTPS URL | 0 | HTTP status plus content |
| http_request | HTTP or HTTPS URL | 0 | Custom method, headers, payload and optional response match |
| dns | resolver IP/hostname | e.g. 53 | Direct dig query: A, AAAA, CNAME, TXT, MX, NS |
| tls | IP/hostname | e.g. 443 | Validated TLS handshake and leaf certificate expiry threshold |
| mqtt | broker IP/hostname | e.g. 1883/8883 | MQTT 3.1.1 clean-session publish/subscribe round-trip, QoS 0 |

TLS and HTTPS use certificate chain/hostname verification. No insecure_skip_verify option; configure a trusted PEM CA for internal services. HTTP redirects are off by default; if enabled, only same-origin redirects (up to five) are allowed. System proxy variables are not used by HTTP checker. All checks use engine context with timeout. ICMP and DNS use Linux utilities directly, without shell.

## Installation and migration (keep Step 02 data)
Stop the Step 02 process in its terminal with Ctrl+C. Keep the old project and DB.
Install missing packages:
```bash
sudo apt update
sudo apt install -y build-essential sqlite3 iputils-ping dnsutils unzip curl python3 openssl
```
Copy ZIP to Linux and extract (from ZIP location):
```bash
mkdir -p ~/projects
unzip NCM_STEP03_v0.3.0.zip -d ~/projects
cd ~/projects/ncm_step03
```
Build:
```bash
go mod tidy
go fmt ./...
CGO_ENABLED=1 go test ./...
mkdir -p bin
CGO_ENABLED=1 go build -o bin/ncm ./cmd/ncm
```
The driver remains github.com/mattn/go-sqlite3 v1.14.32 (same CGO dependency as Step 02). go mod tidy requires module download when cache is absent.

If Step 02 database exists and uses default location, make a safe backup copy to the fresh project **before** initializing Step 03 (do not overwrite an existing Step 03 database):
```bash
mkdir -p data
chmod 700 data
test -f ~/projects/ncm_step02/data/ncm.db && test ! -e data/ncm.db && sqlite3 ~/projects/ncm_step02/data/ncm.db ".backup 'data/ncm.db'"
```
If you used a different database_path in Step 02, replace the path above. If no old database exists, skip backup and create a new one. If Step 03 database already exists, omit the backup command and verify which database is correct. Check config.json; should point to data/ncm.db. Adjust port if 8080 is occupied.

```bash
./bin/ncm -config config.json -init-db
chmod 600 data/ncm.db
sqlite3 data/ncm.db 'PRAGMA user_version;'
sqlite3 data/ncm.db 'PRAGMA table_info(monitors);'
```
Expected schema version: 2. The migration adds options_json TEXT DEFAULT '{}' and leaves existing monitor IDs and incidents unchanged. The backup is independent from the original Step 02 database.

## Local lab — nine checks
1. In NCM project directory, import bundled sample monitors (only localhost). Do not blindly import into a production database.
```bash
sqlite3 data/ncm.db < examples/demo.sql
sqlite3 -header -column data/ncm.db "SELECT name,type,host,port,enabled FROM monitors;"
```
If the old Step 02 "Local TCP Test" is enabled, it still requires its port 18081 service. Either keep that lab service running or, with NCM stopped, disable only that sample:
```bash
sqlite3 data/ncm.db "UPDATE monitors SET enabled=0 WHERE name='Local TCP Test';"
```
An open incident on a disabled monitor remains in history until that monitor is re-enabled and recovers; no fabricated recovery is performed.

2. Terminal A: launch the bundled lab fixture. TCP 18082, UDP 18083, HTTP 18084, UDP DNS 18053; binds only 127.0.0.1.
```bash
cd ~/projects/ncm_step03
python3 examples/lab_services.py
```
3. Terminal B: NCM runs in foreground:
```bash
cd ~/projects/ncm_step03
./bin/ncm -config config.json
```
4. Terminal C:
```bash
curl -fsS http://127.0.0.1:8080/healthz
curl -fsS http://127.0.0.1:8080/api/status | python3 -m json.tool
```
Expected: version 0.3.0; nine new enabled monitors become UP after check. Existing enabled monitors may increase count. If ICMP/DNS fail, inspect last_error. Check `ping -c 1 127.0.0.1`, `dig @127.0.0.1 -p 18053 ncm.test A`. Install iputils-ping and dnsutils; do not run NCM as root solely for ping. ICMP permission errors are not proof that a target is offline.
5. Stop fixture with Ctrl+C (not NCM), wait for three failed checks. TCP and UDP echo/HTTP/DNS become DOWN; ICMP localhost remains UP. Restart fixture; after two successes incidents recover.
```bash
sqlite3 -header -column data/ncm.db "SELECT m.name,datetime(i.started_at_ms/1000,'unixepoch','localtime') AS problem_start,datetime(i.recovered_at_ms/1000,'unixepoch','localtime') AS recovery,i.reason FROM incidents i JOIN monitors m ON m.id=i.monitor_id ORDER BY i.id DESC;"
```

## Optional local TLS/HTTPS checks
Use only a throwaway lab certificate and run commands from the NCM directory:
```bash
mkdir -p labcert
chmod 700 labcert
openssl req -x509 -newkey rsa:2048 -nodes -days 30 -keyout labcert/key.pem -out labcert/cert.pem -subj '/CN=127.0.0.1' -addext 'subjectAltName=IP:127.0.0.1'
chmod 600 labcert/key.pem
```
Stop NCM and previous Python lab. Import the two additional monitors:
```bash
sqlite3 data/ncm.db < examples/tls_demo.sql
```
Run Python lab with TLS support (adds HTTPS port 18443), then NCM in another terminal:
```bash
python3 examples/lab_services.py --tls-cert labcert/cert.pem --tls-key labcert/key.pem
```
Inspect /api/status. TLS and HTTPS should be UP if certificate and SAN match and expiry threshold satisfied. ca_file in samples is relative to NCM working directory; use absolute paths for deployment. Do not use this self-signed lab key for production.

## Optional MQTT check
Use an authorized real MQTT 3.1.1 broker or an isolated test broker. A Mosquitto config example binds 127.0.0.1:18883 and allows anonymous access ONLY for loopback lab use. If mosquitto is already installed on a lab host, start it in a separate terminal from NCM directory:
```bash
mosquitto -c examples/mosquitto-lab.conf
```
Install mosquitto only on an appropriate lab host if needed; package installation may start a system broker. Do not change an existing production broker for testing. Stop NCM, import the sample, then start NCM again.
```bash
sqlite3 data/ncm.db < examples/mqtt_demo.sql
./bin/ncm -config config.json
```
The monitor creates a fresh client ID and randomized topic under mqtt_topic_prefix, subscribes, publishes a random token with retain=false and checks the same token received. No transaction or retained messages. It does not test QoS 1/2, MQTT 5, WebSockets or a separate subscriber application. To test a real broker configure host, port, dedicated topic prefix authorized for publish/subscribe, mqtt_tls, ca_file, mqtt_username and mqtt_password_env (optional, password supplied in an environment variable). Use TLS with credentials; avoid plaintext MQTT credential transmission.

## Configuration examples and framing
options_json is per monitor. JSON values in the following examples are literal JSON (not shell).
### TCP echo ASCII, CRLF delimiter
```json
{
  "payload": "ECHO TEST",
  "payload_format": "ascii",
  "send_terminator": "crlf",
  "expected": "ECHO TEST",
  "match": "exact",
  "response_mode": "delimiter",
  "response_delimiter": "\r\n"
}
```
Request bytes are ECHO TEST followed by CR LF. The received delimiter is removed before matching. ascii means literal UTF-8 bytes; use JSON escaping for CR/LF characters. HEX supports whitespace-separated bytes. Do not add a terminator twice.

### TCP echo binary
```json
{
  "payload": "00 01 02 FF",
  "payload_format": "hex",
  "expected": "00 01 02 FF",
  "expected_format": "hex",
  "match": "exact",
  "response_mode": "length",
  "response_bytes": 4
}
```
TCP is a byte stream. Select a protocol frame boundary:
- length: read exactly response_bytes (default exact expected length); bytes after that frame are not tested.
- delimiter: read through response_delimiter, strip delimiter before match. Include delimiter in response limit.
- eof: wait for peer to close; use only if protocol closes after response.
- first_byte: only for match:any; verifies at least one byte received.
- match exact: equality of selected frame; contains: byte subsequence; regex: Go regular expression; any: nonempty response.
- contains/regex require explicit TCP response_mode. For UDP the single datagram is the frame; no TCP framing. Default max_response_bytes=65536; range 1..1048576.
- TCP connect alone does not prove the application is responding. Request-response does.
- Error examples: CONNECT_FAILED, SEND_FAILED, RESPONSE_TIMEOUT, RESPONSE_FAILED, RESPONSE_MISMATCH, HTTP_STATUS, TLS_CERTIFICATE_EXPIRING, MQTT_CONNECTION_REFUSED.

### HTTP custom (use dedicated safe test endpoint)
```json
{
  "method": "POST",
  "headers": {"Content-Type":"application/json"},
  "payload": "{\"type\":\"echo\"}",
  "status_codes": [200],
  "match": "contains",
  "expected": "OK"
}
```
Methods: GET, HEAD, POST, PUT, PATCH, DELETE, OPTIONS. Do not use mutations against live business data. Never use production payment messages or other real transaction payloads. Default success 200–299. Without match, http_request tests status only. http_content requires expected/match. HTTP body content is bounded and matched as bytes; no JSONPath at this step. Do not place secrets in URLs, payload or durable options_json; the current API has no authentication, use localhost. Internal CA file optional.

### DNS
```json
{"dns_name":"ncm.test","dns_type":"A","dns_expected":"127.0.0.1"}
```
dns_expected optional; no expected means any valid answer of requested type. For MX/NS/CNAME compare hostname, for TXT compare assembled text, A/AAAA compare IP. No test of DNSSEC at this stage.

### TLS
```json
{"tls_min_days":14,"server_name":"service.internal","ca_file":"/path/to/trusted-ca.pem"}
```
TLS negotiation verifies server certificate/hostname and checks leaf time remaining. Set TLS min days 0 for validity only. It does not test certificate revocation/OCSP or mutual TLS.

### MQTT
```json
{"mqtt_topic_prefix":"ncm/health","mqtt_tls":true,"mqtt_username":"ncm_probe","mqtt_password_env":"NCM_MQTT_PASSWORD"}
```
The prefix must be an authorized test topic. Actual topic suffix and message contain random nonce. Password is read from process environment, not SQLite. If a password is used, set it securely before startup. Options are loaded only at startup. An invalid enabled monitor config stops startup with monitor name and configuration error, rather than generating false incident.

## Validation
- Step 02 source is retained and schema migration logic and all sample SQL were exercised using Python SQLite; old monitor/incident preserved, schema v2 and integrity_check OK.
- Python TCP, UDP, HTTP GET/POST, HTTPS and DNS lab fixtures were tested locally with corresponding Python clients.
- Go compiler not available in packaging environment. Go code and tests (fragmented TCP, binary mismatch, UDP, HTTP custom, HTTPS/TLS, DNS parser, MQTT mock broker and v1 migration) are included but not compiled or executed here. Run go test ./... on target. ICMP, real dig execution and real MQTT broker not verified in this environment.
