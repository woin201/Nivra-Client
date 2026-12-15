"""Package the Windows x64 release. Python 3.10+ and Go 1.24.4."""
import hashlib
import io
import os
from pathlib import Path
import re
import subprocess
import urllib.request
from zipfile import ZipFile, ZipInfo, ZIP_DEFLATED

ROOT = Path(__file__).resolve().parent
os.chdir(ROOT)
version = re.search(r'const version = "([0-9.]+)"', Path('formats.go').read_text(encoding="utf-8")).group(1)
target = Path("dist")
target.mkdir(exist_ok=True)
def digest(data):
    return hashlib.sha256(data).hexdigest()

def download(name, url, expected):
    path = target / name
    if path.exists():
        data = path.read_bytes()
    else:
        with urllib.request.urlopen(url,timeout=120) as r:
            data = r.read(64*1024*1024)
    if digest(data) != expected:
        raise ValueError(f"SHA256 mismatch for {name}")
    path.write_bytes(data)
    return data

binary = download("mihomo-windows.zip",
 "https://github.com/MetaCubeX/mihomo/releases/download/v1.19.35/mihomo-windows-amd64-compatible-v1.19.35.zip",
 "ef7dd4dfd66a3c0f89325b6a69a946ca0962f5419c2e35df70d64647cde5dc6a")
with ZipFile(io.BytesIO(binary)) as z:
    core=z.read("mihomo-windows-amd64-compatible.exe")
if digest(core)!="c9fd94ddd922bbf0151d046f3b3db4f4be02da9f8bfc32cf288acde0cd507f27":
    raise ValueError("Unexpected core")
src=download("mihomo-source-v1.19.35.zip",
 "https://codeload.github.com/MetaCubeX/mihomo/zip/refs/tags/v1.19.35",
 "158224195fb642cfa4c048b10acbc783852e87e0f46cddf4ac9c9133997e5d2a")
env=dict(os.environ,GOOS="windows",GOARCH="amd64",CGO_ENABLED="0")
subprocess.run(["go","build","-buildvcs=false","-trimpath","-ldflags=-s -w -H windowsgui","-o","dist/Nivra.exe","."], env=env,check=True)
app=(target/"Nivra.exe").read_bytes()
sums=f"{digest(app)}  Nivra.exe\n{digest(core)}  mihomo.exe\n"
package = target / f"Nivra-{version}-Windows-x64.zip"
files = {"Nivra.exe":app, "mihomo.exe":core, "README-RU.txt":Path("docs/README-RU.txt").read_bytes(),
"SHA256.txt":sums.encode(), "source/mihomo-source-v1.19.35.zip":src, "TESTS.txt":Path("docs/TESTS.txt").read_bytes()}
for path in Path("licenses").glob("*.txt"):
    files[path.as_posix()]=path.read_bytes()
for pattern in ("*.go", "go.mod", "go.sum", "*.ico", "*.syso", "*.manifest", "winres.json", "mark.png"):
    for path in ROOT.glob(pattern):
        files["source/"+path.name]=path.read_bytes()
with ZipFile(package,"w") as z:
    for name in sorted(files):
        info=ZipInfo("Nivra/"+name,(2026,1,1,0,0,0))
        info.create_system=3
        info.external_attr=0o100644<<16
        z.writestr(info,files[name],compress_type=ZIP_DEFLATED,compresslevel=7)
(target/"SHA256SUMS.txt").write_bytes((digest(package.read_bytes())+"  "+package.name+"\n"+sums).encode())
print((target/"SHA256SUMS.txt").read_text())
