#!/usr/bin/env python3
"""Prépare une nouvelle version : python3 outils/publier.py. Il reste à faire commit et push sur main."""
import datetime, hashlib, json, os, subprocess, sys, zipfile

R = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
T, NOM = R + '/telecharger/', 'PoE2-Stash-Valeur'
os.makedirs(T, exist_ok=True)
try:
    old = json.load(open(T + 'version.json'))['version']
except OSError:
    old = 0
v = max(int(datetime.date.today().strftime('%Y%m%d')) * 100 + 1, old + 1)
exe = f'{R}/{NOM}.exe'
subprocess.run(['go', 'test', '.'], cwd=R + '/app', check=True)
subprocess.run([sys.executable, '-I', R + '/outils/verifier_page.py'], check=True)
subprocess.run(['go', 'build', '-trimpath', '-ldflags', f'-H windowsgui -s -w -X main.version={v}', '-o', exe, '.'],
               cwd=R + '/app', check=True, env={**os.environ, 'GOOS': 'windows', 'GOARCH': 'amd64', 'CGO_ENABLED': '0'})
with zipfile.ZipFile(f'{T}{NOM}.zip', 'w', zipfile.ZIP_DEFLATED, compresslevel=9) as z:
    z.write(exe, NOM + '.exe')
    z.write(R + '/LICENCES.md', 'LICENCES.txt')
sha = hashlib.sha256(open(f'{T}{NOM}.zip', 'rb').read()).hexdigest()
json.dump({'version': v, 'sha256': sha}, open(T + 'version.json', 'w'), indent=1)
print('Version', v)
