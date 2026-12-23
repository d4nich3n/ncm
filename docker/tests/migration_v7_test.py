"""Exercise the shipped v7 migration and retention SQL on a populated v6 DB."""
import re,sqlite3,unittest
from pathlib import Path
ROOT=Path(__file__).resolve().parents[1]/"internal"/"database"
DAY=86400000
NOW=200*DAY
def setup():
    db=sqlite3.connect(":memory:")
    db.execute("PRAGMA foreign_keys=ON")
    db.executescript((ROOT/"schema.sql").read_text())
    db.execute("ALTER TABLE monitors ADD COLUMN options_json TEXT NOT NULL DEFAULT '{}'")
    for v in range(3,7):db.executescript((ROOT/f"migration_v{v}.sql").read_text())
    db.executescript("""INSERT INTO monitor_groups(name) VALUES('LAB');
    INSERT INTO monitors(name,group_name,host,port) VALUES('router','LAB','127.0.0.1',3306),('second','LAB','127.0.0.2',3306);
    INSERT INTO users(username,password_hash,role,created_at_ms) VALUES('admin','hash','admin',1000),('operator','hash','operator',1000);
    INSERT INTO sessions(token_hash,user_id,created_at_ms,last_seen_ms,expires_at_ms) VALUES('token',2,1000,1000,99000000000);
    INSERT INTO sounds(sound_key,name,filename,mime,data) VALUES('custom','Custom','alert.wav','audio/wav',X'010203');
    UPDATE monitors SET sound_name='custom' WHERE id=1;
    PRAGMA user_version=6;""")
    events=[
        (1,NOW-60*DAY,NOW-31*DAY,None), # expires
        (1,NOW-40*DAY,NOW-2*DAY,None),  # recent recovery, retained
        (1,NOW-40*DAY,None,None),       # still open, retained
        (2,NOW-50*DAY,None,NOW-31*DAY),# old administrative closure
    ]
    for mid,start,rec,closed in events:
        db.execute("""INSERT INTO incidents(monitor_id,started_at_ms,recovered_at_ms,closed_at_ms,reason,monitor_name,monitor_group,monitor_type,monitor_host,monitor_port)
        VALUES(?,?,?,?,?,'router','LAB','tcp','127.0.0.1',3306)""",(mid,start,rec,closed,"test"))
    for n in (1,2,3,4):
        db.execute("INSERT INTO incident_notes(incident_id,created_at_ms,actor,note) VALUES(?,?,?,?)",(n,NOW-1,"admin",f"note {n}"))
    for t in (NOW-31*DAY,NOW-2*DAY):
        db.execute("""INSERT INTO transient_failures(monitor_id,started_at_ms,recovered_at_ms,failures,reason,monitor_name,monitor_group,monitor_type,monitor_host,monitor_port)
        VALUES(1,?,?,1,'short','router','LAB','tcp','127.0.0.1',3306)""",(t-1000,t))
    for t in (NOW-181*DAY,NOW-32*DAY,NOW-DAY):
        db.execute("INSERT INTO audit_log(timestamp_ms,actor,action,target,outcome,remote_ip) VALUES(?,'operator','login','session','success','127.0.0.1')",(t,))
    db.commit()
    return db
def migrate(db):
    db.executescript("BEGIN;"+(ROOT/"migration_v7.sql").read_text()+"PRAGMA user_version=7;COMMIT;")
class V7Test(unittest.TestCase):
    def test_migration_and_delete_keeps_history(self):
        db=setup()
        before={n:db.execute(f"SELECT * FROM {n} ORDER BY 1").fetchall() for n in ("monitors","incidents","incident_notes","transient_failures","users","sessions","audit_log","monitor_groups","sounds")}
        migrate(db)
        for n,rows in before.items():self.assertEqual(db.execute(f"SELECT * FROM {n} ORDER BY 1").fetchall(),rows,n)
        self.assertEqual(db.execute("PRAGMA user_version").fetchone(),(7,))
        with self.assertRaises(sqlite3.IntegrityError):db.execute("DELETE FROM monitors WHERE id=1")
        db.execute("UPDATE incidents SET closed_at_ms=?,closure_reason='monitor_deleted' WHERE monitor_id=1 AND recovered_at_ms IS NULL AND closed_at_ms IS NULL",(NOW,))
        db.execute("DELETE FROM monitors WHERE id=1")
        self.assertEqual(db.execute("SELECT count(*) FROM connectivity_events WHERE monitor_id=1").fetchone(),(5,))
        self.assertEqual(db.execute("SELECT closure_reason FROM incidents WHERE id=3").fetchone(),("monitor_deleted",))
        db.execute("DELETE FROM users WHERE id=2")
        self.assertEqual(db.execute("SELECT count(*) FROM sessions").fetchone(),(0,))
        self.assertEqual(db.execute("SELECT count(*) FROM audit_log WHERE actor='operator'").fetchone(),(3,))
        db.execute("DELETE FROM monitors WHERE id=2")
        db.execute("DELETE FROM monitor_groups WHERE name='LAB'")
        db.execute("INSERT INTO monitors(name,host,port) VALUES('new','127.0.0.1',1234)")
        self.assertGreater(db.execute("SELECT id FROM monitors WHERE name='new'").fetchone()[0],2)
        with self.assertRaises(sqlite3.IntegrityError):db.execute("INSERT INTO monitors(id,name,host,port) VALUES(1,'reuse','127.0.0.1',1234)")
        with self.assertRaises(sqlite3.IntegrityError):db.execute("DELETE FROM monitor_groups WHERE name='Default'")
        self.assertEqual(db.execute("PRAGMA integrity_check").fetchone(),("ok",))
        self.assertEqual(db.execute("PRAGMA foreign_key_check").fetchall(),[])
    def test_retention_and_nonreused_ids(self):
        db=setup();migrate(db)
        sql=dict((table,query) for query,table in [(m.group(0),m.group(1)) for m in re.finditer(r'DELETE FROM (incidents|transient_failures|audit_log) WHERE [^"]+', (ROOT/"retention.go").read_text())])
        self.assertEqual(len(sql),3)
        self.assertEqual(db.execute(sql["incidents"],(NOW-30*DAY,)).rowcount,2)
        self.assertEqual(db.execute(sql["transient_failures"],(NOW-30*DAY,)).rowcount,1)
        self.assertEqual(db.execute(sql["audit_log"],(NOW-180*DAY,)).rowcount,1)
        self.assertEqual(db.execute("SELECT id FROM incidents ORDER BY id").fetchall(),[(2,),(3,)])
        self.assertEqual(db.execute("SELECT incident_id FROM incident_notes ORDER BY id").fetchall(),[(2,),(3,)])
        self.assertEqual(db.execute("SELECT count(*) FROM audit_log").fetchone(),(2,))
        self.assertEqual(db.execute(sql["audit_log"],(NOW-30*DAY,)).rowcount,1)
        db.execute("DELETE FROM audit_log")
        db.execute("INSERT INTO audit_log(timestamp_ms,actor,action,target,outcome,remote_ip) VALUES(?,'admin','login','session','success','127.0.0.1')",(NOW,))
        self.assertGreater(db.execute("SELECT max(id) FROM audit_log").fetchone()[0],3)
        self.assertEqual(db.execute("PRAGMA foreign_key_check").fetchall(),[])
if __name__=="__main__":unittest.main()
