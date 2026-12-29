package service

import "testing"

func TestUltraOpenVPNRemote(t *testing.T) {
	data := "CLIENT_LIST\tclient\t192.0.2.1:1234\t10.0.0.1\t\t123\t456\tdate\t100\tclient\t0\nCLIENT_LIST\tclient\t192.0.2.2:1234\t10.0.0.1\t\t123\t456\tdate\t100\tother\t0"
	got := openVPNPeers(data, 7, 10)
	if len(got) != 1 || got[0].IP != "192.0.2.1" || got[0].ID != 7 {
		t.Fatal(got)
	}
}

func TestUltraRadiusAttribution(t *testing.T) {
	for _, proto := range []string{"openconnect", "ikev2", "sstp", "pptp", "l2tp"} {
		s := &RadiusService{}
		s.bindUltraStation("10.0.0.2", proto, 4, "user", "192.0.2.5")
		if len(s.radiusPeers()) != 0 {
			t.Fatal("no session")
		}
		s.sessions = map[string]*radiusSession{"x": {email: "user", inboundId: 4, protocol: proto, ip: "10.0.0.2"}}
		if peers := s.radiusPeers(); len(peers) != 1 || peers[0].IP != "192.0.2.5" {
			t.Fatal(proto, peers)
		}
		s.bindUltraStation("10.0.0.2", proto, 4, "other", "192.0.2.6")
		if len(s.radiusPeers()) != 0 {
			t.Fatal("recycled address")
		}
		s.bindUltraStation("10.0.0.2", proto, 4, "user", "not an IP")
		if len(s.radiusPeers()) != 0 {
			t.Fatal("invalid address")
		}
	}
}
