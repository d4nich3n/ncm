from pathlib import Path
import sqlite3
import re
import unittest
ROOT=Path(__file__).resolve().parents[1]/"internal"/"database"
def script(name): return (ROOT/name).read_text()
class MigrationTest(unittest.TestCase):
    def test_upgrade(self):
        db=sqlite3.connect(":memory:")
        db.execute("PRAGMA foreign_keys=ON")
        db.executescript(script("schema.sql"))
        db.execute("ALTER TABLE monitors ADD COLUMN options_json TEXT NOT NULL DEFAULT '{}'")
        db.executescript(script("migration_v3.sql"))
        db.executescript(script("migration_v4.sql"))
        db.executescript("""PRAGMA user_version=4;
        INSERT INTO monitors(name,host,port) VALUES('Router','127.0.0.1',3306);
        INSERT INTO users(username,password_hash,role,created_at_ms) VALUES('admin','hash','admin',1000);
        INSERT INTO incidents(monitor_id,started_at_ms,reason,monitor_name,monitor_group,monitor_type,monitor_host,monitor_port)
        VALUES(1,1000,'old','Router','Default','tcp','127.0.0.1',3306);
        INSERT INTO audit_log(timestamp_ms,actor,action,target,outcome,remote_ip) VALUES(1,'admin','login','session','success','127.0.0.1');""")
        db.executescript("BEGIN;"+script("migration_v5.sql")+"PRAGMA user_version=5;COMMIT;")
        self.assertEqual(db.execute("PRAGMA user_version").fetchone()[0],5)
        self.assertEqual(db.execute("PRAGMA integrity_check").fetchone()[0],"ok")
        self.assertEqual(db.execute("SELECT username,password_hash FROM users").fetchone(),("admin","hash"))
        self.assertEqual(db.execute("SELECT COUNT(*) FROM audit_log").fetchone()[0],1)
        self.assertEqual(db.execute("SELECT reason,acknowledged_at_ms FROM connectivity_events").fetchone(),("old",None))
        src=script("incidents.go")
        insert=re.search(r'`(INSERT INTO transient_failures.*?DO NOTHING)`',src,re.S).group(1)
        ack=re.search(r'`(UPDATE incidents SET acknowledged_at_ms=.*?)`',src,re.S).group(1)
        add=re.search(r'`(INSERT INTO incident_notes.*?)`',src,re.S).group(1)
        flap=re.search(r'`(SELECT m.id,m.name,m.group_name.*?ORDER BY COUNT\(\*\) DESC,m.id)`',src,re.S).group(1)
        self.assertEqual(db.execute(ack,(2000,"op",1)).rowcount,1)
        self.assertEqual(db.execute(ack,(3000,"admin",1)).rowcount,0)
        self.assertEqual(db.execute(add,(3000,"op","test",1,0)).rowcount,1)
        db.execute("UPDATE incidents SET recovered_at_ms=4000 WHERE id=1")
        for start in [5000,8000]:
            params=(1,start,start,start+1000,1,"timeout","Router","Default","tcp","127.0.0.1",3306)
            db.execute(insert,params)
            db.execute(insert,params)
        self.assertEqual(db.execute("SELECT COUNT(*) FROM transient_failures").fetchone()[0],2)
        self.assertEqual(db.execute(flap,(0,10000,3)).fetchone()[6:9],(3,2,1))
        self.assertEqual(db.execute(flap,(600001,700000,3)).fetchall(),[])
        db.execute("UPDATE monitors SET enabled=0 WHERE id=1")
        self.assertEqual(db.execute(flap,(0,10000,3)).fetchall(),[])
        self.assertEqual(db.execute("PRAGMA foreign_key_check").fetchall(),[])
if __name__=="__main__":unittest.main()
