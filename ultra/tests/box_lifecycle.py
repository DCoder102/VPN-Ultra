"""Fresh disposable HTTP lab only. Uses the local panel's authenticated API."""
import secrets
import subprocess
import time
from pathlib import Path
from lab import api, ultra


def cert():
    subprocess.run(["openssl", "req", "-nodes", "-x509", "-newkey", "rsa:2048",
                    "-subj", "/CN=localhost", "-days", "1", "-keyout", "/root/key.pem",
                    "-out", "/root/cert.pem"], check=True, stderr=subprocess.DEVNULL)


def wait_for(predicate):
    for _ in range(25):
        if predicate():
            return
        time.sleep(1)
    raise TimeoutError("sing-box state did not converge")


def state():
    return ultra("sing-box/status")


assert not state()["installed"]
cert()
subprocess.run(["/usr/local/x-ui/x-ui", "cert", "-webCert", "/root/cert.pem",
                "-webCertKey", "/root/key.pem"], check=True, stdout=subprocess.DEVNULL)
assert state()["certificate"] and state()["bundled"]
ultra("sing-box/install", {})
assert state()["enabled"]
ids = [2147483646, 2147483647]
user = "test-" + secrets.token_hex(5)
api("clients/add", dict(client=dict(email=user, enable=True, subId=secrets.token_hex(16)),
                        inboundIds=[], vpnInboundIds=ids), True)
assert sorted(ultra("access?email=" + user)["inbounds"]) == ids
wait_for(lambda: state()["running"])
cert()
wait_for(lambda: Path("/etc/vpn-ultra/sing-box/cert.pem").read_bytes() == Path("/root/cert.pem").read_bytes())
ultra("sing-box/disable", {})
assert not state()["enabled"] and not state()["running"]
ultra("sing-box/enable", {})
wait_for(lambda: state()["running"])
ultra("sing-box/remove", {})
assert not state()["installed"] and not state()["running"]
print("PASS: core lifecycle, shared user and panel certificate renewal")
