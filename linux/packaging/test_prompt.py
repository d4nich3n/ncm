import os
from pathlib import Path
import tempfile
import subprocess
import pexpect
import shutil

root=Path(__file__).resolve().parent/"deb/DEBIAN"
with tempfile.TemporaryDirectory() as t:
    t=Path(t)
    conf=t/"debconf.conf"
    conf.write_text(f"""Config: privateconfig
Templates: privatetemplates

Name: privateconfig
Driver: File
Filename: {t}/config.dat

Name: privatetemplates
Driver: File
Filename: {t}/templates.dat
""")
    shutil.copyfile(root/"templates",t/"ncm.templates")
    script=t/"ncm.postinst"
    # Exact debconf interaction used in postinst, without installing anything.
    post=(root/"postinst").read_text()
    block=post[post.index('    db_set ncm/start-service false'):post.index('    if [ "$start_choice" = true ]; then')]
    script.write_text("#!/bin/sh\nset -eu\n. /usr/share/debconf/confmodule\n"+block+'echo "RESULT=$start_choice"\n')
    script.chmod(0o755)
    env={**os.environ,"DEBCONF_SYSTEMRC":str(conf),"DEBCONF_PRIORITY":"high","TERM":"xterm","DEBIAN_FRONTEND":"noninteractive","LC_ALL":"C"}
    out=subprocess.run([str(script),"configure"],env=env,check=True,text=True,capture_output=True)
    assert "RESULT=false" in out.stdout+out.stderr,out
    print("debconf noninteractive: default No PASS")
    env["DEBIAN_FRONTEND"]="readline"
    for answer,expected in (("yes","true"),("no","false")):
        child=pexpect.spawn(str(script),["configure"],env=env,encoding="utf-8",timeout=8)
        child.expect("Enable and start NCM service now\\?")
        # Readline may print a prompt suffix; send an explicit selection.
        child.sendline(answer)
        child.expect(f"RESULT={expected}")
        child.expect(pexpect.EOF)
        child.close()
        assert child.exitstatus==0
        print(f"debconf interactive {answer or 'default'} -> {expected}: PASS")
