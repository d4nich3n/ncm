import importlib.machinery
import importlib.util
import json
from pathlib import Path
import os
import sqlite3
import subprocess
import tempfile
import unittest

ROOT=Path(__file__).resolve().parent
SCRIPT=ROOT/"deb/usr/bin/ncm-import-existing"
loader=importlib.machinery.SourceFileLoader("ncm_import",str(SCRIPT))
spec=importlib.util.spec_from_loader(loader.name,loader)
imp=importlib.util.module_from_spec(spec)
loader.exec_module(imp)
# In the workspace we are not root. Exercise permissions without chown.
imp.secure=lambda path,uid,gid,mode: os.chmod(path,mode)
TEMPLATE=ROOT/"deb/usr/share/ncm/config.default.json"

class ImportTest(unittest.TestCase):
    def setUp(self):
        self.tmp=tempfile.TemporaryDirectory()
        self.base=Path(self.tmp.name)
        self.source=self.base/"old";self.source.mkdir()
        (self.source/"tls").mkdir()
        self.etc=self.base/"etc";self.etc.mkdir()
        (self.etc/"tls").mkdir();(self.etc/"ca").mkdir()
        self.state=self.base/"state";self.state.mkdir()
        (self.etc/"config.json").write_bytes(TEMPLATE.read_bytes())
        cfg=json.loads(TEMPLATE.read_text())
        cfg.update(database_path="data/ncm.db",listen_address="192.0.2.10",
                   tls_cert_file="tls/ncm.crt",tls_key_file="tls/ncm.key")
        cfg["retention"]["audit_days"]=180
        (self.source/"config.json").write_text(json.dumps(cfg))
        subprocess.run([str(ROOT/"ncm"),"-config",str(self.source/"config.json"),"-init-db"],check=True,capture_output=True)
        self.db=sqlite3.connect(self.source/"data/ncm.db")
        self.db.execute("PRAGMA journal_mode=WAL")
        self.db.execute("PRAGMA foreign_keys=ON")
        self.db.execute("INSERT INTO monitor_groups(name) VALUES('LAB')")
        self.db.execute("INSERT INTO monitors(name,group_name,host,port,options_json) VALUES('router','LAB','127.0.0.1',443,?)",(json.dumps({"ca_file":"tls/ncm.crt","expected":"PONG"}),))
        self.db.execute("INSERT INTO users(username,password_hash,role,created_at_ms) VALUES('admin','test-hash','admin',1)")
        self.db.execute("INSERT INTO incidents(monitor_id,started_at_ms,recovered_at_ms,reason,monitor_name) VALUES(1,100,200,'test','router')")
        self.db.execute("INSERT INTO incident_notes(incident_id,created_at_ms,actor,note) VALUES(1,150,'admin','test note')")
        self.db.execute("INSERT INTO sounds(sound_key,name,filename,mime,data) VALUES('custom','Custom','alert.wav','audio/wav',X'010203')")
        self.db.execute("UPDATE monitors SET sound_name='custom' WHERE id=1")
        self.db.execute("INSERT INTO audit_log(timestamp_ms,actor,action,target,outcome,remote_ip) VALUES(42,'admin','login','session','success','local')")
        self.db.commit()
        # WAL sync is intentionally left to SQLite's backup API.
        (self.source/"tls/ncm.crt").write_bytes(b"test certificate bytes")
        (self.source/"tls/ncm.key").write_bytes(b"test private key bytes")
        self.original_config=(self.source/"config.json").read_bytes()
    def tearDown(self):
        self.db.close()
        self.tmp.cleanup()
    def run_import(self):
        imp.import_existing(self.source,self.etc,self.state,TEMPLATE,os.getuid(),os.getgid(),check_process=False)
    def test_copy_and_preserve(self):
        original={t:self.db.execute(f"SELECT * FROM {t}").fetchall() for t in ("users","incidents","incident_notes","audit_log","sounds","monitor_groups")}
        self.run_import()
        cfg=json.loads((self.etc/"config.json").read_text())
        self.assertEqual(cfg["database_path"],str(self.state/"ncm.db"))
        self.assertEqual(cfg["retention"]["audit_days"],180)
        self.assertEqual(cfg["listen_address"],"192.0.2.10")
        self.assertEqual(Path(cfg["tls_cert_file"]).read_bytes(),b"test certificate bytes")
        self.assertEqual(Path(cfg["tls_key_file"]).read_bytes(),b"test private key bytes")
        d=sqlite3.connect(self.state/"ncm.db")
        imp.verify_db(d)
        for table,rows in original.items():
            self.assertEqual(d.execute(f"SELECT * FROM {table}").fetchall(),rows,table)
        options=json.loads(d.execute("SELECT options_json FROM monitors WHERE id=1").fetchone()[0])
        self.assertEqual(Path(options["ca_file"]).read_bytes(),b"test certificate bytes")
        self.assertEqual(options["expected"],"PONG")
        self.assertEqual(json.loads(self.db.execute("SELECT options_json FROM monitors").fetchone()[0])["ca_file"],"tls/ncm.crt")
        self.assertEqual((self.source/"config.json").read_bytes(),self.original_config)
        d.close()
        # Re-import refuses to overwrite or touch the new install.
        with self.assertRaisesRegex(RuntimeError,"already exists"):self.run_import()
        subprocess.run([str(ROOT/"ncm"),"-config",str(self.etc/"config.json"),"-init-db"],check=True,capture_output=True)
    def test_tls_collision_rolls_back(self):
        (self.etc/"tls/ncm.key").write_text("existing key")
        with self.assertRaises(FileExistsError):self.run_import()
        self.assertFalse((self.state/"ncm.db").exists())
        self.assertFalse((self.etc/"tls/ncm.crt").exists())
        self.assertEqual((self.etc/"tls/ncm.key").read_text(),"existing key")
        self.assertEqual((self.etc/"config.json").read_bytes(),TEMPLATE.read_bytes())
    def test_config_collision(self):
        (self.etc/"config.json").write_text('{"other":true}')
        with self.assertRaisesRegex(RuntimeError,"not the untouched"):self.run_import()
        self.assertFalse((self.state/"ncm.db").exists())
    def test_wrong_schema(self):
        self.db.execute("PRAGMA user_version=6")
        self.db.commit()
        with self.assertRaisesRegex(RuntimeError,"schema 7"):self.run_import()
        self.assertFalse((self.state/"ncm.db").exists())
        self.assertEqual((self.etc/"config.json").read_bytes(),TEMPLATE.read_bytes())

if __name__=="__main__":unittest.main()
