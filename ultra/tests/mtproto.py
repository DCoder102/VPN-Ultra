"""Anonymous protocol ping through the isolated lab proxy. No account or login."""
import asyncio
import logging
from collections import defaultdict
from pathlib import Path
import secrets
import subprocess
import sys

if len(sys.argv) == 1:
    script = str(Path(__file__).resolve())
    from lab import ultra, json
    row = next(item for item in ultra("inbounds") if item["remark"] == "mtproto")
    client = json.loads(row["settings"])["clients"][0]
    subprocess.run(["ip", "netns", "exec", "dial", "python3", script,
                    "client"], input=client["secret"].encode(), check=True)
    sys.exit()

from telethon.network import MTProtoSender
from telethon.network.connection import ConnectionTcpMTProxyRandomizedIntermediate
from telethon.tl.functions import PingRequest


async def test():
    logs = defaultdict(lambda: logging.getLogger("lab"))
    proxy = ("172.30.0.1", 4455, "dd" + sys.stdin.read().strip())
    conn = ConnectionTcpMTProxyRandomizedIntermediate(
        "149.154.167.51", 443, 2, loggers=logs, proxy=proxy)
    sender = MTProtoSender(None, loggers=logs, retries=1, auto_reconnect=False)
    try:
        await sender.connect(conn)
        nonce = secrets.randbits(60)
        pong = await sender.send(PingRequest(nonce))
        assert pong.ping_id == nonce
        print("PASS MTProto ping")
    finally:
        await sender.disconnect()


asyncio.run(asyncio.wait_for(test(), timeout=25))
