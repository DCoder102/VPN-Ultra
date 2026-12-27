//go:build ignore

// Build with the prepared worker's go.mod. Only for dialawg in the lab namespace.
package main

import (
	"bufio"
	"log"
	"net"
	"os"
	"strconv"
	"strings"

	"github.com/Jipok/wgctrl-go"
	"github.com/Jipok/wgctrl-go/wgtypes"
)

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func main() {
	if _, err := os.Stat("/root/ultra-disposable"); err != nil {
		log.Fatal("not a lab")
	}
	fields := map[string]string{}
	scan := bufio.NewScanner(os.Stdin)
	for scan.Scan() {
		k, v, ok := strings.Cut(scan.Text(), "=")
		if ok {
			fields[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	check(scan.Err())
	integer := func(k string) *int { v, err := strconv.Atoi(fields[k]); check(err); return &v }
	str := func(k string) *string { v := fields[k]; return &v }
	private, err := wgtypes.ParseKey(fields["PrivateKey"])
	check(err)
	public, err := wgtypes.ParseKey(fields["PublicKey"])
	check(err)
	endpoint, err := net.ResolveUDPAddr("udp", fields["Endpoint"])
	check(err)
	_, cidr, err := net.ParseCIDR(fields["AllowedIPs"])
	check(err)
	peer := wgtypes.PeerConfig{PublicKey: public, Endpoint: endpoint, AllowedIPs: []net.IPNet{*cidr}}
	if value := fields["PresharedKey"]; value != "" {
		key, err := wgtypes.ParseKey(value)
		check(err)
		peer.PresharedKey = &key
	}
	ctl, err := wgctrl.New()
	check(err)
	defer ctl.Close()
	check(ctl.ConfigureDevice("dialawg", wgtypes.Config{PrivateKey: &private, ReplacePeers: true, Peers: []wgtypes.PeerConfig{peer},
		Jc: integer("Jc"), Jmin: integer("Jmin"), Jmax: integer("Jmax"), S1: integer("S1"), S2: integer("S2"),
		H1: str("H1"), H2: str("H2"), H3: str("H3"), H4: str("H4")}))
}
