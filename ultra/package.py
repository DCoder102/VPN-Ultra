"""Assemble the same tar layout the upstream installer verifies and stages."""
from pathlib import Path
import hashlib
import io
import sys
import tarfile
import zipfile

base, panel, worker, output = map(Path, sys.argv[1:5])
extra = [('sing-box-core', Path(sys.argv[5]))] if len(sys.argv) >= 6 else []
if len(sys.argv)==9: extra.extend([("trusttunnel-core", Path(sys.argv[7])),("TrustTunnel-LICENSE",Path(sys.argv[8]))])
if len(sys.argv)>=7: extra.append(("mieru-core", Path(sys.argv[6])))
arch = base.name.removeprefix('x-ui-linux-').removesuffix('.tar.gz')
expected = {
    'amd64':'7aa3b6126dc28e72605965e239cdb18fff87d065f555ac634694713b74ce3086',
    'arm64':'0ac5479484ec6256319cf88ffa5e640d941ee243075a4725e465fd17d805d701',
}
if hashlib.sha256(base.read_bytes()).hexdigest() != expected[arch]:
    sys.exit('3x-ui v3.13.0 archive checksum mismatch')
root = Path(__file__).resolve().parents[1]
output.mkdir(parents=True, exist_ok=True)
archive = output / base.name
if base.resolve() == archive.resolve():
    sys.exit('Use a separate output directory')
with tarfile.open(base) as src, tarfile.open(archive, 'w:gz', compresslevel=5) as dest:
    for m in src:
        name = m.name.removeprefix('./')
        if name.startswith('x-ui/bin/') and m.isfile() and '..' not in name.split('/'):
            dest.addfile(m, src.extractfile(m))
    for filename, path in [('VERSION',root/'internal/config/version'), ('x-ui',panel), ('ultra-worker',worker), ('vpn-ultra.service',root/'ultra/vpn-ultra.service'),
                           ('vpn-ultra',root/'ultra/vpn-ultra'), ('sing-box.sh',root/'ultra/sing-box.sh'), ('service-install.sh',root/'ultra/service-install.sh'), ('service-setup.py',root/'ultra/service-setup.py'), ('LICENSE',root/'LICENSE'), ('NOTICE.md',root/'NOTICE.md'), ('x-ui.sh',root/'x-ui.sh'), ('x-ui.rc',root/'x-ui.rc')] + extra:
        if not path.stat().st_size:
            sys.exit('Empty file ' + str(path))
        data = path.read_bytes()
        if (path in (panel, worker) or filename in ("sing-box-core","mieru-core","trusttunnel-core")) and (not data.startswith(b'\x7fELF') or data[18:20] != {'amd64':b'>\0','arm64':b'\xb7\0'}[arch]):
            sys.exit('Wrong Linux executable architecture')
        info=tarfile.TarInfo('x-ui/'+filename)
        info.mode=0o644 if filename in ('LICENSE','TrustTunnel-LICENSE','NOTICE.md','vpn-ultra.service') else 0o755
        info.size=len(data)
        dest.addfile(info,io.BytesIO(data))
    for distro in ('debian','arch','rhel'):
        unit='x-ui.service.'+distro
        data=(root/unit).read_bytes().replace(b'[Unit]',b'[Unit]\nWants=vpn-ultra.service\nAfter=vpn-ultra.service')
        data=data.replace(b'[Service]', b'[Service]\nConfigurationDirectory=vpn-ultra/sing-box\nConfigurationDirectoryMode=0700\nReadWritePaths=-/etc/vpn-ultra/sing-box -/etc/vpn-ultra/managed')
        info=tarfile.TarInfo('x-ui/'+unit)
        info.size=len(data)
        dest.addfile(info,io.BytesIO(data))
with tarfile.open(archive) as check:
    check.getmember('x-ui/bin/xray-linux-'+arch)
digest=hashlib.sha256(archive.read_bytes()).hexdigest()
(output/(base.name+'.sha256')).write_text(digest+'  '+base.name+'\n')
(output/'install.sh').write_bytes((root/'install.sh').read_bytes())
print(archive, digest)
version = (root/'internal/config/version').read_text().strip()
bundle = output / f"VPN-Ultra-v{version}-linux-{arch}.zip"
with zipfile.ZipFile(bundle, 'w', compression=zipfile.ZIP_STORED) as zipped:
    for path in (archive, output/(base.name+'.sha256'), output/'install.sh',
                 root/'README.md', root/'NOTICE.md', root/'LICENSE'):
        zipped.write(path, path.name)
    zipped.write(root/'docs/ultra-integration.md', 'docs/ultra-integration.md')
with zipfile.ZipFile(bundle) as zipped:
    if zipped.testzip():
        sys.exit("Invalid ZIP payload")
print(bundle, hashlib.sha256(bundle.read_bytes()).hexdigest())
