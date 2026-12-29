"""Build input for TrustTunnel 1.3.1. Retain the single IP for older panels."""
from pathlib import Path
import sys
p=Path(sys.argv[1])/"lib/src/metrics.rs"
s=p.read_text()
def replace(marker, value, count=1):
    global s
    if s.count(marker)!=count:
        raise ValueError(marker)
    s=s.replace(marker,value)
replace("struct ClientSummary {","struct ClientSummary {\n    ips: std::collections::BTreeSet<IpAddr>,")
replace("or_insert(ClientSummary {","or_insert(ClientSummary {\n                    ips: Default::default(),",2)
replace("if entry.ip.is_none() {","""if info.sessions > 0 {
                    if let Some(ip) = info.ip {
                        entry.ips.insert(ip);
                    }
                }
                if entry.ip.is_none() {""")
replace("fn clients_summary_merges_configured_and_runtime() {","""fn vpn_ultra_distinct_ips() {
        let m = metrics(true);
        let mut guards = vec![];
        for (id,ip) in [("a","192.0.2.1"),("b","192.0.2.1"),("c","192.0.2.2")] {
            m.register_connection(id.into(),Some(ip.parse().unwrap()));
            guards.push(m.clone().client_sessions_counter(Protocol::Http2,id.into(),Some("demo".into())));
        }
        let count = || m.clients_summary(&[]).into_iter().find(|u| u.username=="demo").unwrap().ips.len();
        assert_eq!(count(),2);
        guards.pop();
        assert_eq!(count(),1);
    }

    #[test]
    fn clients_summary_merges_configured_and_runtime() {""")
p.write_text(s)
