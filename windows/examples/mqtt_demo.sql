INSERT OR IGNORE INTO monitor_groups(name) VALUES('STEP03 LAB');
INSERT INTO monitors(name,group_name,type,host,port,interval_seconds,timeout_seconds,options_json)
VALUES ('LAB - MQTT Roundtrip','STEP03 LAB','mqtt','127.0.0.1',18883,10,4,
        '{"mqtt_topic_prefix":"ncm/lab"}')
ON CONFLICT(name) DO NOTHING;
