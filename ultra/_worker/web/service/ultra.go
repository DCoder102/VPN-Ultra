package service

import (
	"encoding/json"
	"fmt"
	"github.com/mhsanaei/3x-ui/v2/database/model"
	"github.com/mhsanaei/3x-ui/v2/xray"
)

// UltraBridges produces only the synthetic listeners and tunnel egresses.
// Never import the v2 template, API, routing defaults or native Xray inbounds.
func UltraBridges() (*xray.Config, error) {
	var s XrayService
	cfg := &xray.Config{}
	rows, err := s.inboundService.GetAllInbounds()
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if !row.Enable {
			continue
		}
		var b *xray.InboundConfig
		switch row.Protocol {
		case model.L2TP:
			b = s.l2tpService.GetDokodemoConfig(row)
		case model.PPTP:
			b = s.pptpService.GetDokodemoConfig(row)
		case model.OPENVPN:
			b = s.openvpnService.GetDokodemoConfig(row)
		case model.OPENCONNECT:
			b = s.ocservService.GetDokodemoConfig(row)
		case model.SSTP:
			b = s.sstpService.GetDokodemoConfig(row)
		case model.IKEV2:
			b = s.ikev2Service.GetDokodemoConfig(row)
		case model.WGC:
			b = s.wgcService.GetDokodemoConfig(row)
		case model.AWG:
			b = s.awgService.GetDokodemoConfig(row)
		case model.GRE:
			b = s.greService.GetDokodemoConfig(row)
		case model.MTPROTO:
			b = s.mtprotoService.GetSocksConfig(row)
		case model.SSH:
			b = s.sshService.GetSocksConfig(row)
		default:
			return nil, fmt.Errorf("unexpected protocol %q", row.Protocol)
		}
		if b != nil {
			b.Tag = fmt.Sprintf("ultra-%s-%d", row.Protocol, row.Id)
			cfg.InboundConfigs = append(cfg.InboundConfigs, *b)
		}
	}
	tunnels := (&VpnOutboundService{}).List()
	ssh := (&SshOutboundService{}).List()
	// Give inactive tunnels an explicit blackhole even without a v2 template.
	fallback := make([]map[string]string, 0, len(tunnels))
	for _, t := range tunnels {
		fallback = append(fallback, map[string]string{"tag": t.Tag, "protocol": "blackhole"})
	}
	cfg.OutboundConfigs, _ = json.Marshal(fallback)
	if err := applySshOutboundsWith(cfg, ssh); err != nil {
		return nil, err
	}
	if err := applyVpnOutboundsWith(cfg, tunnels); err != nil {
		return nil, err
	}
	carriers, problems := vpnOutCarrierPlan(tunnels, ssh, nil)
	if len(problems) > 0 {
		return nil, fmt.Errorf("invalid tunnel carrier: %v", problems)
	}
	if err := applyCarrierBridgesWith(cfg, carriers); err != nil {
		return nil, err
	}
	return cfg, nil
}
