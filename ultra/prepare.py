"""Apply the worker overlay to a fresh, pinned vpn-ui checkout. No host configuration."""
from pathlib import Path
import shutil
import tarfile
import hashlib
import sys

source = Path(sys.argv[1]).resolve()
pin = '8044e0ad45c60149439546ea0fd99371a4d3c03d'
bundle = Path(__file__).parent / "vendor/vpn-ui-1.9.4.tar.gz"
if hashlib.sha256(bundle.read_bytes()).hexdigest() != "d39be95fe0f1bbb13463ff30c1097e654ff79f4ceb548e7bf5d0739cc51c1b59":
    sys.exit("Unexpected worker source digest")
source.mkdir(exist_ok=False)
with tarfile.open(bundle) as archive:
    if archive.pax_headers.get("comment") != pin:
        sys.exit("Expected vpn-ui v1.9.4 at " + pin)
    archive.extractall(source, filter="data")

# DKMS sources are embedded verbatim. CRLF makes the shell include a carriage
# return in BUILT_MODULE_NAME and DKMS then fails to find the compiled .ko.
for path in (source / "awgsrc/src").rglob("*"):
    if path.is_file():
        blob = path.read_bytes()
        if b"\0" not in blob and b"\r\n" in blob:
            path.write_bytes(blob.replace(b"\r\n", b"\n"))


def edit(name, before, after):
    path = source / name
    body = path.read_text(encoding="utf-8")
    if body.count(before) != 1:
        sys.exit(f"Unexpected source in {name}: {before}")
    path.write_text(body.replace(before, after), encoding="utf-8", newline="\n")

# Provisioning can report a nonfatal warning when DKMS fails. Keep a retry
# available in the catalog even if an earlier run recorded the selection.
edit("web/service/corecatalog.go", "Installed: c.builtin || installed[c.name],",
     'Installed: c.builtin || (installed[c.name] && (c.name != "awg" || moduleAvailable(amneziawgModule))),')

# Retain the OpenVPN helper subcommands invoked through os.Executable().
# The normal entry point runs only the private socket. No upstream web listener,
# Xray installer/watchdog, subscription listener, Telegram bot or update service.
edit("main.go", "func main() {", """func main() {
    if len(os.Args) == 1 || os.Args[1] == "run" {
        requireRoot()
        initLogger()
        if err := web.RunUltra(sub.UltraSubscription); err != nil { log.Fatal(err) }
        return
    }
    switch os.Args[1] {
    case "-v", "--version", "version":
        fmt.Println("VPN Ultra worker """ + (Path(__file__).parent.parent / "internal/config/version").read_text().strip() + """")
        return
    case "openvpn-auth", "openvpn-connect", "openvpn-disconnect", "openvpn-evict":
        // OpenVPN clears the environment of auth/connect/disconnect hooks.
        // Set the socket service's runtime DB explicitly for these helpers.
        os.Setenv("VPNUI_DB_FOLDER", "/run/vpn-ultra")
        os.Setenv("VPNUI_LOG_FOLDER", "/var/log/vpn-ultra")
    default:
        log.Fatal("Unsupported worker command")
    }""")
# systemd already reaps the worker cgroup. Never remove the host's own
# systemd units or kill matching third-party daemons by process name.
proc = (source / "web/service/procmgr.go").read_text(encoding="utf-8")
start = proc.index("func migrateFromSystemd() {")
end = proc.index("\n}",start)+2
edit("web/service/procmgr.go", proc[start:end], "func migrateFromSystemd() {}")
# The local control socket has a single locale. Avoid a concurrent write to
# the global web localizer on every request.
edit("web/locale/locale.go", "// setup bot locale", "LocalizerWeb = localizerDefault")
edit("web/service/xray.go", "func (s *XrayService) RestartXray(isForce bool) error {",
     """func (s *XrayService) RestartXray(isForce bool) error { return nil }

func (s *XrayService) unusedStandaloneRestart(isForce bool) error {""")
# Reuse the original startup ordering through daemon initialization.
web = (source / "web/web.go").read_text(encoding="utf-8")
init = web[web.index("func (s *Server) startTask() {"):web.index("s.customGeoService.EnsureOnStartup()")]
init = init.replace("startTask()", "initUltra()") + "}\n"
with (source / "web/web.go").open("a", encoding="utf-8", newline="\n") as out:
    out.write("\n" + init)
# Do not mark a failed setup as installed. A pending reboot remains visible.
edit("web/service/core.go", "var ss SettingService\n\t\tif err := ss.SetVpnProvisioned(true);", """for _, step := range cs.ProvisionState().Steps {
            if !step.OK && !step.Warn {
                provisionRun.mu.Lock()
                provisionRun.running = false
                provisionRun.done = true
                provisionRun.mu.Unlock()
                return
            }
        }
        var ss SettingService
        if err := ss.SetVpnProvisioned(true);""")
# The donor SSH daemon binds all interfaces even when a listen IP was posted.
ssh = "web/service/ssh_server.go"
edit(ssh, "hostKey   string //", "listen string\n\thostKey   string //")
edit(ssh, "hostKey:   settings.HostKey,", "listen: inbound.Listen, hostKey: settings.HostKey,")
edit(ssh, "if in.Port != srv.port ||", "if in.Listen != srv.listen || in.Port != srv.port ||")
edit(ssh, 'net.Listen("tcp", fmt.Sprintf(":%d", inbound.Port))',
     'net.Listen("tcp", net.JoinHostPort(inbound.Listen, fmt.Sprint(inbound.Port)))')
# Keep protocol paths stable, customize the names on newly issued certificates.
for filename in ("openvpn", "openconnect", "sstp", "ikev2"):
    f = source / "web/service" / (filename + ".go")
    f.write_text(f.read_text(encoding="utf-8").replace('[]string{"vpn-ui"}', '[]string{"VPN Ultra"}').replace('CommonName: "vpn-ui', 'CommonName: "VPN Ultra'), encoding="utf-8", newline="\n")
for file in (Path(__file__).parent / "_worker").rglob("*.go"):
    shutil.copyfile(file, source / file.relative_to(Path(__file__).parent / "_worker"))

# Ubuntu 7.0 ABI 38+ backported the UDP tunnel socket API independently
# of the release helper. See amnezia-vpn/amneziawg-linux-kernel-module
# commits 70ae2481c and 0bcc6dfaf.
socket_src = "awgsrc/src/socket.c"
for sock in ("new4", "new6"):
    call = f"setup_udp_tunnel_sock(net, {sock}, &cfg);"
    edit(socket_src, call, f"""#if LINUX_VERSION_CODE >= KERNEL_VERSION(7, 1, 5) || (defined(UTS_UBUNTU_RELEASE_ABI) && LINUX_VERSION_CODE >= KERNEL_VERSION(7, 0, 0) && UTS_UBUNTU_RELEASE_ABI >= 38)
    setup_udp_tunnel_sock(net, {sock}->sk, &cfg);
#else
    {call}
#endif""")
for arg, new_arg in (("sock->sk_socket", "sock"), ("new4", "new4->sk")):
    edit(socket_src, f"udp_tunnel_sock_release({arg});", f"""#if LINUX_VERSION_CODE >= KERNEL_VERSION(7, 1, 5)
    udp_tunnel_sock_release({new_arg});
#else
    udp_tunnel_sock_release({arg});
#endif""")

for svc in ("wgc", "awg"):
    marker = 'dk := iface + "|" + pk'
    edit(f"web/service/{svc}.go", marker, """if info.enable && peer.Endpoint != nil {
                ultraObserve(inbound.Id, info.email, peer.Endpoint.IP.String())
            }
            """ + marker)

# Keep authenticated station bindings only in worker memory. The station is
# associated with a live accounting session before it can count.
radius = "web/service/radius.go"
edit(radius, "type RadiusService struct {", """type RadiusService struct {
    ultraBindings map[string]ultraBinding""")
edit(radius, "runningRadius = s", "runningRadius = s\n ultraRadius.Store(s)")
edit(radius, "assign := func(ip string) (net.IP, bool) {", """assign := func(ip string) (net.IP, bool) {
    s.bindUltraStation(ip, protocol, inboundId, email, station)""")
edit(radius, "recordOC(ip) // openconnect:", """s.bindUltraStation(ip, protocol, inboundId, email, station)
    recordOC(ip) // openconnect:""")
