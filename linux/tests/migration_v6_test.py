from pathlib import Path
import sqlite3, unittest, re
R=Path(__file__).resolve().parents[1]/"internal"/"database"
class SoundMigration(unittest.TestCase):
 def test_v5_to_v6(self):
  db=sqlite3.connect(":memory:")
  db.execute("PRAGMA foreign_keys=ON")
  db.executescript((R/"schema.sql").read_text())
  db.execute("ALTER TABLE monitors ADD COLUMN options_json TEXT NOT NULL DEFAULT '{}'")
  for v in (3,4,5): db.executescript((R/f"migration_v{v}.sql").read_text())
  db.executescript("""PRAGMA user_version=5;
  INSERT INTO monitors(name,host,port,sound_name) VALUES('Router','127.0.0.1',3306,'database-legacy'),('Muted','127.0.0.1',3307,'none');
  INSERT INTO users(username,password_hash,role,created_at_ms) VALUES('admin','hash','admin',1000);
  INSERT INTO incidents(monitor_id,started_at_ms,reason,monitor_name,monitor_group,monitor_type,monitor_host,monitor_port)
  VALUES(1,1000,'old','Router','Default','tcp','127.0.0.1',3306),(2,1000,'muted','Muted','Default','tcp','127.0.0.1',3307);""")
  db.executescript("BEGIN;"+(R/"migration_v6.sql").read_text()+"PRAGMA user_version=6;COMMIT;")
  self.assertEqual(db.execute("PRAGMA user_version").fetchone()[0],6)
  self.assertEqual(db.execute("PRAGMA integrity_check").fetchone()[0],"ok")
  self.assertEqual(db.execute("SELECT sound_key FROM sounds ORDER BY id").fetchall(),[("default",),("none",),("database-legacy",)])
  self.assertEqual(db.execute("SELECT count(*) FROM users").fetchone()[0],1)
  self.assertEqual(db.execute("SELECT count(*) FROM incidents").fetchone()[0],2)
  self.assertEqual(db.execute("SELECT sound_name FROM monitors WHERE id=1").fetchone()[0],"database-legacy")
  self.assertRaises(sqlite3.IntegrityError,db.execute,"DELETE FROM sounds WHERE sound_key='database-legacy'")
  self.assertRaises(sqlite3.IntegrityError,db.execute,"DELETE FROM sounds WHERE sound_key='default'")
  self.assertRaises(sqlite3.IntegrityError,db.execute,"UPDATE monitors SET sound_name='missing' WHERE id=1")
  s=(R/"sounds.go").read_text()
  query=re.search(r'`(SELECT i.id,m.id,m.name,s.id,s.name,s.updated_at_ms.*?ORDER BY i.id)`',s,re.S).group(1)
  self.assertEqual(len(db.execute(query).fetchall()),1)
  db.execute("UPDATE incidents SET acknowledged_at_ms=2000,acknowledged_by='admin' WHERE id=1")
  self.assertEqual(db.execute(query).fetchall(),[])
  db.execute("UPDATE incidents SET acknowledged_at_ms=NULL,recovered_at_ms=3000 WHERE id=1")
  self.assertEqual(db.execute(query).fetchall(),[])
  db.execute("UPDATE monitors SET sound_name='default' WHERE id=1")
  db.execute("DELETE FROM sounds WHERE sound_key='database-legacy'")
  self.assertEqual(db.execute("PRAGMA foreign_key_check").fetchall(),[])
if __name__=="__main__":unittest.main()
