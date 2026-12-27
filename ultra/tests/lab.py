"""Only for a fresh, disposable Debian VM provisioned with the lab settings."""
import json
import os
from pathlib import Path
import secrets
import sys
import time
import urllib.parse
import urllib.request

os.umask(0o077)
if os.geteuid() or not Path("/root/ultra-disposable").is_file():
    sys.exit("Run only inside the disposable lab")
os.chdir('/root')
base = "http://127.0.0.1:21671/labprivate/panel/api/"
http = urllib.request.build_opener(urllib.request.ProxyHandler({}))
token = Path("token").read_text().strip()


def api(route, fields=None, as_json=False):
    data = None
    headers = {"Host": "172.30.0.1", "Authorization": "Bearer " + token}
    if fields is not None:
        if as_json:
            headers["Content-Type"] = "application/json"
            data = json.dumps(fields).encode()
        else:
            data = urllib.parse.urlencode(fields).encode()
    req = urllib.request.Request(base + route, data=data, headers=headers)
    with http.open(req, timeout=100) as response:
        raw = response.read()
    if "/ovpn/" in route and b'dev tun' in raw:
        return raw
    result = json.loads(raw)
    if not result["success"]:
        raise RuntimeError(route, result["msg"])
    return result.get("obj")


def ultra(route, fields=None):
    return api("ultra/" + route, fields)


ports = dict(openvpn=1194, openconnect=4443, ssh=2222, wgc=50182, gre=0,
             mtproto=4455, pptp=1723, sstp=4444, l2tp=1701, ikev2=500, awg=50183)


def create(name):
    print("Setting up", name, flush=True)
    opt = next(c for c in ultra('overview')['catalog'] if c['name'] == name)
    if not opt['installed'] and not opt.get('builtin'):
        ultra('core/' + name + '/install', dict(confirm='yes'))
        for _ in range(300):
            time.sleep(2)
            if not ultra('progress')['install']['running']:
                break
        else:
            raise TimeoutError(name)
        status = next(c for c in ultra('overview')['catalog'] if c['name'] == name)
        if not status['installed']:
            raise RuntimeError("Provisioning incomplete for " + name)
    if any(item['remark'] == name for item in (ultra('inbounds') or [])):
        return
    settings = json.loads(ultra('defaults/' + name))
    if name in ['openvpn', 'openconnect', 'sstp', 'ikev2']:
        settings.update(ultra('certificate/' + name, {}))
    if name == 'openconnect':
        Path('oc.pem').write_text(settings['certificate'])
    if name == 'l2tp':
        settings.update(ipsecPsk=secrets.token_hex(18), allowRaw=True)
    ultra('inbounds', dict(protocol='wg-c' if name == 'wgc' else name, enable='true',
                           remark=name, port=ports[name], settings=json.dumps(settings)))


def assign():
    rows = {r['remark']: r['id'] for r in ultra('inbounds')}
    email = "lab-account"
    if not Path("lab-sub").exists():
        sub = secrets.token_hex(16)
        payload = dict(client=dict(email=email, enable=True, subId=sub), inboundIds=[],
                       vpnInboundIds=list(rows.values()))
        api("clients/add", payload, True)
        Path("lab-sub").write_text(sub)
    else:
        ultra("access", dict(email=email, ids=json.dumps(list(rows.values()))))
    user = ultra("access?email=" + email)
    assert sorted(user['inbounds']) == sorted(rows.values())
    Path("login").write_text(user['login'] + '\n' + user['password'] + '\n')
    print("PASS panel account", len(rows), "memberships", flush=True)
    if 'openvpn' in rows:
        for proto in ('tcp', 'udp'):
            Path('client-' + proto + '.ovpn').write_bytes(ultra(f"profile/{rows['openvpn']}/ovpn/{proto}"))
    if 'awg' in rows:
        conf = ultra(f"profile/{rows['awg']}/awg?email={user['login']}")[0]['config']
        Path('awg.conf').write_text(conf)
    if 'sstp' in rows:
        item = next(row for row in ultra('inbounds') if row['remark'] == 'sstp')
        Path('sstp.pem').write_text(json.loads(item['settings'])['certificate'])
    if 'wgc' in rows:
        conf = ultra(f"profile/{rows['wgc']}/wgc?email={user['login']}")[0]['config']
        lines = []
        for line in conf.splitlines():
            field, _, value = line.partition('=')
            if field.strip() == 'Address':
                Path('wg-addr').write_text(value.strip().split(',')[0])
            elif field.strip() not in ('DNS', 'MTU'):
                lines.append(line)
        Path('wg.conf').write_text('\n'.join(lines) + '\n')


if __name__ == '__main__':
    for name in sys.argv[1:]:
        create(name)
    assign()
