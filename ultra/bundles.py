"""Import only the Linux daemon files from the pinned GPLv3 vpn-ui release.

Reads Go's embed.file records (see $GOROOT/src/embed/embed.go). The release
itself and every embedded file are checked before copying. No donor program
is executed. Other architectures use upstream's Docker source build instead.
"""
from hashlib import sha256
from pathlib import Path
from struct import unpack_from, pack
import sys

DIGEST = "18ec321d9074b319bd5756508bbc523ab5d95450b832c406acdd72e987a2da8f"
FILES = """xl2tpd xl2tpd-control openvpn pptpd pptpctrl ocserv ocserv-worker
occtl telemt pptp openconnect vpnc-script sstp-pppd-plugin.so
pppd-bundle.tgz accel-ppp-bundle.tgz libreswan-bundle.tgz strongswan-bundle.tgz
sstpc-bundle.tgz""".split()


def read_bundle(binary):
    if sha256(binary).hexdigest() != DIGEST:
        raise ValueError("unexpected vpn-ui v1.9.4 release digest")
    if binary[:6] != b"\x7fELF\x02\x01":
        raise ValueError("expected ELF64 little endian")
    start, = unpack_from("<Q", binary, 32)
    width, count = unpack_from("<HH", binary, 54)
    loads = []
    for i in range(count):
        kind, _, offset, address, _, size = unpack_from("<IIQQQQ", binary, start + width*i)
        if kind == 1:
            loads.append((offset, address, size))

    def occurrences(needle):
        at = binary.find(needle)
        while at >= 0:
            yield at
            at = binary.find(needle, at + 1)

    def lookup(name):
        for pos in occurrences(name):
            for off, addr, size in loads:
                if not off <= pos < off + size:
                    continue
                for rec in occurrences(pack("<QQ", addr + pos - off, len(name))):
                    ptr, length, digest = unpack_from("<QQ16s", binary, rec + 16)
                    for base, va, total in loads:
                        if va <= ptr and 0 < length <= va + total - ptr:
                            data = binary[base + ptr - va:base + ptr - va + length]
                            # cmd/internal/hash.Sum32 and New32 in the pinned Go compiler.
                            raw = sha256(data).digest()
                            small = bytes([raw[0] ^ 0xff]) + raw[1:16]
                            if digest in (small, sha256(b"\x01"+data).digest()[:16]):
                                return data
        raise ValueError(f"missing or corrupt bundle asset {name!r}")

    return {f: lookup(("bin/amd64/" + f).encode()) for f in FILES}


if __name__ == "__main__":
    assets = read_bundle(Path(sys.argv[1]).read_bytes())
    dest = Path(sys.argv[2])
    dest.mkdir(parents=True, exist_ok=True)
    for name, data in assets.items():
        (dest / name).write_bytes(data)
        print(name, len(data))
