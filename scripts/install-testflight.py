"""Install or update Cú's per-user TestFlight sync on the release Mac."""
import os
import plistlib
import shutil
import subprocess
import sys
from pathlib import Path

label = 'cloud.financialsteward.testflight'
domain = f'gui/{os.getuid()}'
folder = Path.home() / 'Library/Application Support/CuTestFlight'
plist = Path.home() / 'Library/LaunchAgents' / f'{label}.plist'
node = shutil.which('node')
if sys.platform != 'darwin' or not node:
    sys.exit('Cần macOS và Node.js 22 trở lên.')
subprocess.run([node, '-e', 'if (parseInt(process.versions.node) < 22) process.exit(1)'], check=True)
source = Path(__file__).with_name('testflight.mjs')
subprocess.run([node, '--check', source], check=True)
os.umask(0o077)
keys = folder / 'keys'
keys.mkdir(parents=True, exist_ok=True)
folder.chmod(0o700)
keys.chmod(0o700)
plist.parent.mkdir(parents=True, exist_ok=True)
job = {
    'Label': label, 'ProgramArguments': [node, str(folder / source.name)],
    'RunAtLoad': True, 'StartInterval': 300, 'WatchPaths': [str(keys)],
    'ProcessType': 'Background',
}
if subprocess.run(['launchctl', 'print', f'{domain}/{label}'], capture_output=True).returncode == 0:
    subprocess.run(['launchctl', 'bootout', f'{domain}/{label}'], check=True)
shutil.copyfile(source, folder / source.name)
plist.write_bytes(plistlib.dumps(job))
subprocess.run(['launchctl', 'bootstrap', domain, plist], check=True)
print('Thư mục Individual API Key:', keys)
print('Trạng thái:', folder / 'status.txt')
