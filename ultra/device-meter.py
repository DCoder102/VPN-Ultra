#!/usr/bin/env python3
"""Meter one dedicated Linux mesh interface. No packet content is inspected."""
import fcntl
import json
import os
from pathlib import Path
import re
import ssl
import subprocess
import sys
import time
import urllib.request
from urllib.parse import urlsplit


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args):
        return None


def nft(text):
    subprocess.run(["nft", "-f", "-"], input=text, text=True, check=True, timeout=3)


def gate(dev, table):
    # This table belongs solely to this instance. Atomic replacement also
    # invalidates any remaining permission after a process restart.
    rules = [f"add table inet {table}", f"delete table inet {table}",
             f"add table inet {table}",
             f"add set inet {table} permit {{ type ifname; flags timeout; }}"]
    for chain, fields in [("input", ["iifname"]), ("output", ["oifname"]),
                          ("forward", ["iifname", "oifname"])]:
        rules.append(f"add chain inet {table} {chain} {{ type filter hook {chain} priority -5; policy accept; }}")
        for field in fields:
            rules.append(f'add rule inet {table} {chain} {field} "{dev}" {field} != @permit drop')
    nft("\n".join(rules)+"\n")


def lease(dev, table, allow):
    text = f"flush set inet {table} permit\n"
    if allow:
        text += f'add element inet {table} permit {{ "{dev}" timeout 15s }}\n'
    nft(text)


def advance(state, generation, tx, rx):
    same = generation == state.get("generation")
    for key, current in [("up", tx), ("down", rx)]:
        old = state.get("last_"+key, current)
        delta = current - old if same and current >= old else current
        state[key] = state.get(key, 0) + (delta if "generation" in state else 0)
        state["last_"+key] = current
    state["generation"] = generation
    state["seq"] = state.get("seq", 0) + 1


def run(config):
    os.umask(0o077)
    if config.stat().st_mode & 0o077:
        raise ValueError("configuration must be private")
    cfg = json.loads(config.read_text())
    dev = cfg["interface"]
    if not re.fullmatch(r"(?:tailscale|nebula|vu-nebula)[0-9]{0,5}", dev) or len(dev)>15:
        raise ValueError("expected a dedicated mesh interface")
    url = cfg["url"]
    u = urlsplit(url)
    if u.scheme != "https" or not u.hostname or u.username or u.password or u.query or u.fragment:
        raise ValueError("HTTPS panel URL required")
    if not re.fullmatch("[a-f0-9]{64}", cfg["token"]):
        raise ValueError("invalid device token")
    base = Path("/var/lib/vpn-ultra-meter")
    base.mkdir(mode=0o700, exist_ok=True)
    lock = (base/(dev+".lock")).open("a")
    fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
    path = base/(dev+".json")
    table = "vu_meter_"+dev.replace("-", "_")
    gate(dev, table)
    state = json.loads(path.read_text()) if path.exists() else {}
    if state.get("device", cfg["id"]) != cfg["id"]:
        raise ValueError("new enrollment requires separate counter state")
    state["device"] = cfg["id"]
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect(),
        urllib.request.HTTPSHandler(context=ssl.create_default_context(cafile=cfg.get("ca"))))
    iface = Path("/sys/class/net")/dev
    boot = Path("/proc/sys/kernel/random/boot_id").read_text().strip()
    while True:
        try:
            index = (iface/"ifindex").read_text().strip()
            tx, rx = [int((iface/"statistics"/(k+"_bytes")).read_text()) for k in ("tx","rx")]
            if (iface/"ifindex").read_text().strip() != index:
                continue
            advance(state, boot+":"+index, tx, rx)
            temp = path.with_suffix(".next")
            with temp.open("w") as f:
                json.dump(state, f)
                f.flush()
                os.fsync(f.fileno())
            os.replace(temp, path)
            payload = {k:state[k] for k in ("seq","up","down")}
            req = urllib.request.Request(url, data=json.dumps(payload).encode(),
                headers={"Authorization":"Bearer "+cfg["token"],"Content-Type":"application/json"})
            with opener.open(req, timeout=4) as res:
                result = json.loads(res.read(2048))
            lease(dev,table,result.get("allow") is True and result.get("seq")==state["seq"])
        except (OSError, ValueError, subprocess.SubprocessError) as err:
            print("Meter unavailable:", type(err).__name__, file=sys.stderr, flush=True)
        time.sleep(5)


if __name__ == "__main__":
    run(Path(sys.argv[1]))
