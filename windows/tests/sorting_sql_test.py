"""Exercise whitelisted Go ORDER BY expressions using the actual SQLite schema."""
import re
import sqlite3
import unittest
from pathlib import Path
ROOT=Path(__file__).resolve().parents[1]/"internal"/"database"

def schema(db):
    db.executescript((ROOT/"schema.sql").read_text())
    db.execute("ALTER TABLE monitors ADD COLUMN options_json TEXT NOT NULL DEFAULT '{}'")
    for v in range(3,7):
        db.executescript((ROOT/f"migration_v{v}.sql").read_text())
    db.execute("PRAGMA user_version=6")

def expressions(filename, func):
    s=(ROOT/filename).read_text().split(func+"(",1)[1]
    m=re.search(r"fields\s*:=\s*map\[string\]string\{(.*?)\}",s,re.S)
    return dict(re.findall(r'"([^"]+)"\s*:\s*"([^"]+)"',m.group(1)))

class SortingTest(unittest.TestCase):
    def setUp(self):
        self.db=sqlite3.connect(":memory:")
        self.db.execute("PRAGMA foreign_keys=ON")
        schema(self.db)
        self.db.execute("INSERT INTO monitors(name,host,port) VALUES('Router','127.0.0.1',1234)")
        for i in range(1,66):
            self.db.execute("""INSERT INTO transient_failures(monitor_id,started_at_ms,recovered_at_ms,failures,reason,monitor_name,monitor_group,monitor_type,monitor_host,monitor_port)
            VALUES(1,?,?,?,?,?,'LAB','tcp','127.0.0.1',1234)""",(i*1000,i*1000+i,1,"timeout",f"Monitor {66-i:02d}"))
    def tearDown(self):
        self.db.close()
    def test_event_order_and_pages(self):
        ex=expressions("incidents.go","eventOrder")
        self.assertEqual(len(ex),9)
        for expr in ex.values():
            for direction in ("asc","desc"):
                self.db.execute(f"SELECT id FROM connectivity_events ORDER BY {expr} {direction},id DESC LIMIT 50").fetchall()
        def page(offset,dir):
            return self.db.execute(f"SELECT monitor_name FROM connectivity_events WHERE kind='transient' AND monitor_group='LAB' ORDER BY {ex['name']} {dir},id DESC LIMIT 50 OFFSET ?",(offset,)).fetchall()
        a,b=page(0,"asc"),page(50,"asc")
        self.assertEqual((len(a),len(b),a[0],b[-1]),(50,15,("Monitor 01",),("Monitor 65",)))
        self.assertEqual(page(0,"desc")[0],("Monitor 65",))
        self.assertEqual(self.db.execute(f"SELECT started_at_ms FROM connectivity_events ORDER BY {ex['duration']} desc LIMIT 1").fetchone(),(65000,))
        self.assertEqual(self.db.execute("PRAGMA user_version").fetchone(),(6,))
        self.assertEqual(self.db.execute("PRAGMA integrity_check").fetchone(),("ok",))
        self.assertEqual(self.db.execute("PRAGMA foreign_key_check").fetchall(),[])
    def test_audit_snapshot(self):
        ex=expressions("auth.go","SortedAuditEvents")
        for n in range(405):
            self.db.execute("INSERT INTO audit_log(timestamp_ms,actor,action,target,outcome,remote_ip) VALUES(?,?,?,?,?,?)",(n,f"actor{404-n:03d}","login","session","success","127.0.0.1"))
        anchor=self.db.execute("SELECT MAX(id) FROM audit_log").fetchone()[0]
        for expr in ex.values():
            self.db.execute(f"SELECT id FROM audit_log WHERE id<=? ORDER BY {expr} asc,id DESC LIMIT 201 OFFSET ?",(anchor,0)).fetchall()
        def page(offset):
            return self.db.execute(f"SELECT id,actor FROM audit_log WHERE id<=? ORDER BY {ex['actor']} asc,id DESC LIMIT 200 OFFSET ?",(anchor,offset)).fetchall()
        a=page(0)
        self.db.execute("INSERT INTO audit_log(timestamp_ms,actor,action,target,outcome,remote_ip) VALUES(999,'aaa','login','session','success','127.0.0.1')")
        b,c=page(200),page(400)
        self.assertEqual((len(a),len(b),len(c)),(200,200,5))
        self.assertEqual(len(set(i for i,_ in a+b+c)),405)
        self.assertEqual(a[0][1],"actor000")
        self.assertNotIn("aaa",[name for _,name in a+b+c])
if __name__=="__main__":unittest.main()
