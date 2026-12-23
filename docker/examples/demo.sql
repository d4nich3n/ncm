INSERT OR IGNORE INTO monitor_groups(name) VALUES('STEP03 LAB');
INSERT INTO monitors(name,group_name,type,host,port,interval_seconds,timeout_seconds,
                     failure_threshold,recovery_threshold,sound_name,enabled,options_json)
VALUES
 ('LAB - Ping','STEP03 LAB','icmp','127.0.0.1',0,5,2,3,2,'default',1,'{}'),
 ('LAB - TCP Port','STEP03 LAB','tcp','127.0.0.1',18082,5,2,3,2,'default',1,'{}'),
 ('LAB - TCP Echo ASCII','STEP03 LAB','tcp_request','127.0.0.1',18082,5,2,3,2,'default',1,
  '{"payload":"ECHO TEST","send_terminator":"crlf","expected":"ECHO TEST","match":"exact","response_mode":"delimiter","response_delimiter":"\r\n"}'),
 ('LAB - TCP Echo HEX','STEP03 LAB','tcp_request','127.0.0.1',18082,5,2,3,2,'default',1,
  '{"payload":"00 01 02 FF","payload_format":"hex","expected":"00 01 02 FF","expected_format":"hex","match":"exact","response_mode":"length","response_bytes":4}'),
 ('LAB - UDP Echo','STEP03 LAB','udp_request','127.0.0.1',18083,5,2,3,2,'default',1,
  '{"payload":"HELLO","expected":"HELLO","match":"exact"}'),
 ('LAB - HTTP Status','STEP03 LAB','http','http://127.0.0.1:18084/health',0,5,2,3,2,'default',1,
  '{"status_codes":[200]}'),
 ('LAB - HTTP Content','STEP03 LAB','http_content','http://127.0.0.1:18084/health',0,5,2,3,2,'default',1,
  '{"match":"contains","expected":"\"status\":\"ok\""}'),
 ('LAB - HTTP POST Echo','STEP03 LAB','http_request','http://127.0.0.1:18084/echo',0,5,2,3,2,'default',1,
  '{"method":"POST","headers":{"Content-Type":"application/json"},"payload":"{\"test\":\"PING\"}","expected":"{\"test\":\"PING\"}","match":"exact"}'),
 ('LAB - DNS A','STEP03 LAB','dns','127.0.0.1',18053,5,3,3,2,'default',1,
  '{"dns_name":"ncm.test","dns_type":"A","dns_expected":"127.0.0.1"}')
ON CONFLICT(name) DO NOTHING;
