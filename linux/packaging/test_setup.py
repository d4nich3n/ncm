import importlib.machinery
import importlib.util
from pathlib import Path
import tempfile
import json
import types
import unittest
from unittest.mock import patch,call

root=Path(__file__).resolve().parent
loader=importlib.machinery.SourceFileLoader("setup",str(root/"deb/usr/bin/ncm-setup"))
spec=importlib.util.spec_from_loader(loader.name,loader)
mod=importlib.util.module_from_spec(spec)
loader.exec_module(mod)

class SetupTests(unittest.TestCase):
    def test_choices(self):
        for value,expect in [("",False),("no",False),("YES",True),("y",True)]:
            with patch("builtins.input",return_value=value):
                self.assertEqual(mod.yes_no("start?"),expect)
    def test_missing_admin_defers(self):
        with patch.object(Path,"is_dir",return_value=True), patch.object(mod,"service_active",return_value=False), patch.object(mod,"validate_config"), patch.object(mod,"inspect_db",return_value=(1,0,0)), patch.object(mod.subprocess,"run") as command:
            with self.assertRaisesRegex(RuntimeError,"No enabled admin"):
                mod.activate()
            command.assert_not_called()
    def test_running_old_process_defers(self):
        with patch.object(Path,"is_dir",return_value=True), patch.object(mod,"service_active",return_value=False), patch.object(mod,"validate_config"), patch.object(mod,"inspect_db",return_value=(2,1,0)), patch.object(mod,"running_ncm",return_value=[123]), patch.object(mod.subprocess,"run") as command:
            with self.assertRaisesRegex(RuntimeError,"Another NCM process"):
                mod.activate()
            command.assert_not_called()
    def test_start_and_enable(self):
        with patch.object(Path,"is_dir",return_value=True), patch.object(mod,"service_active",side_effect=[False,True]), patch.object(mod,"validate_config"), patch.object(mod,"inspect_db",return_value=(2,1,0)), patch.object(mod,"running_ncm",return_value=[]), patch.object(mod,"run_user") as app, patch.object(mod.time,"sleep"), patch.object(mod.subprocess,"run") as cmd:
            mod.activate()
            app.assert_called_once_with("-init-db")
            self.assertEqual(cmd.call_args_list,[call(["systemctl","start",mod.UNIT],check=True),call(["systemctl","enable",mod.UNIT],check=True)])
    def test_start_failure_stops_and_does_not_enable(self):
        with patch.object(Path,"is_dir",return_value=True), patch.object(mod,"service_active",side_effect=[False,False]), patch.object(mod,"validate_config"), patch.object(mod,"inspect_db",return_value=(2,1,0)), patch.object(mod,"running_ncm",return_value=[]), patch.object(mod,"run_user"), patch.object(mod.time,"sleep"), patch.object(mod.subprocess,"run") as cmd:
            with self.assertRaisesRegex(RuntimeError,"did not remain active"):
                mod.activate()
            self.assertEqual(cmd.call_args_list,[call(["systemctl","start",mod.UNIT],check=True),call(["systemctl","stop",mod.UNIT],check=False)])
    def test_icmp_guard(self):
        with patch.object(Path,"is_dir",return_value=True), patch.object(mod,"service_active",return_value=False), patch.object(mod,"validate_config"), patch.object(mod,"inspect_db",return_value=(2,1,3)), patch.object(mod,"running_ncm",return_value=[]), patch.object(mod,"run_user") as app, patch.object(mod.subprocess,"run",return_value=types.SimpleNamespace(returncode=1)) as cmd:
            with self.assertRaisesRegex(RuntimeError,"ICMP preflight failed"):
                mod.activate()
            self.assertEqual(cmd.call_args[0][0][0],"systemd-run")
            app.assert_not_called()
    def test_interactive_no_never_starts(self):
        with tempfile.TemporaryDirectory() as t:
            db=Path(t)/"ncm.db";db.touch()
            cfg=Path(t)/"config.json";cfg.write_text(json.dumps({"retention":{"audit_days":180}}))
            with patch.object(mod,"DATABASE",db), patch.object(mod,"CONFIG",cfg), patch.object(mod.sys.stdin,"isatty",return_value=True), patch.object(mod,"validate_config"), patch.object(mod,"inspect_db",return_value=(2,1,0)), patch.object(mod,"yes_no",return_value=False), patch.object(mod,"activate") as start:
                mod.interactive()
                start.assert_not_called()
if __name__=="__main__":unittest.main()
