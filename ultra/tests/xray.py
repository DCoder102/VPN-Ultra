"""Add Xray VLESS to the same primary client and verify HTTPS via a real client."""
from lab import api, Path, json, time, ultra
import subprocess
import sqlite3

with sqlite3.connect("file:/etc/x-ui/x-ui.db?mode=ro", uri=True) as db:
    existing = db.execute("SELECT id FROM inbounds WHERE remark='lab-xray'").fetchone()
    if not existing:
        row = api("inbounds/add", dict(remark="lab-xray", enable=True, port=23440,
                  protocol="vless", settings=dict(clients=[], decryption="none"),
                  streamSettings=dict(network="tcp", security="none"),
                  sniffing=dict(enabled=False, destOverride=[])), True)
        inbound_id = row["id"]
    else:
        inbound_id = existing[0]
    email = "lab-account"
    before = ultra("access?email=" + email)
    if not existing:
        api("clients/" + email + "/attach", dict(inboundIds=[inbound_id]), True)
    user = db.execute("SELECT uuid,sub_id FROM clients WHERE email=?", (email,)).fetchone()
    assert user[0] and user[1] == Path("lab-sub").read_text()
    assert before == ultra("access?email=" + email)
    print("PASS mixed Xray and VPN assignments", flush=True)

config = dict(inbounds=[dict(listen="127.0.0.1", port=10208, protocol="socks",
                             settings=dict(auth="noauth", udp=False))],
              outbounds=[dict(protocol="vless", settings=dict(
                  address="172.30.0.1", port=23440, id=user[0], encryption="none"))])
Path("lab-xray.json").write_text(json.dumps(config))
prefix = ["ip", "netns", "exec", "dial"]
with open("lab-xray.log", "w") as log:
    proc = subprocess.Popen(prefix + ["/usr/local/x-ui/bin/xray-linux-amd64", "run",
                            "-c", "/root/lab-xray.json"], stdout=log, stderr=log)
    try:
        time.sleep(4)
        subprocess.run(prefix + ["curl", "-fsS", "--max-time", "15", "--socks5-hostname",
                       "127.0.0.1:10208", "https://deb.debian.org/debian/README",
                       "-o", "xray.readme"], check=True)
        assert "debian" in Path("xray.readme").read_text().lower()
        print("PASS Xray VLESS")
    finally:
        proc.terminate()
        proc.wait(timeout=10)
