INSERT OR IGNORE INTO monitor_groups(name) VALUES('STEP03 LAB');
INSERT INTO monitors(name,group_name,type,host,port,interval_seconds,timeout_seconds,options_json)
VALUES
 ('LAB - TLS Certificate','STEP03 LAB','tls','127.0.0.1',18443,10,3,
  '{"ca_file":"labcert/cert.pem","tls_min_days":1}'),
 ('LAB - HTTPS','STEP03 LAB','http','https://127.0.0.1:18443/health',0,5,3,
  '{"ca_file":"labcert/cert.pem","status_codes":[200]}')
ON CONFLICT(name) DO NOTHING;
