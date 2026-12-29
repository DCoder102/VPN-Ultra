package service

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"sync"
	"sync/atomic"
	"time"
)

type ultraSource struct {
	ID        int
	Login, IP string
}
type ultraObservation struct {
	ultraSource
	Seen int64
}

var ultraPeers = map[ultraSource]int64{}
var ultraMu sync.Mutex

func ultraObserve(id int, login, ip string) {
	ultraMu.Lock()
	defer ultraMu.Unlock()
	key := ultraSource{id, login, ip}
	now := time.Now().Unix()
	if len(ultraPeers) >= 65536 {
		for k, t := range ultraPeers {
			if t < now-20 {
				delete(ultraPeers, k)
			}
		}
		if len(ultraPeers) >= 65536 {
			return
		}
	}
	ultraPeers[key] = now
}

// Only authenticated transport endpoints, never assigned tunnel addresses.
func UltraLiveIPs() []ultraObservation {
	out := remoteSessions()
	if s := ultraRadius.Load(); s != nil {
		out = append(out, s.radiusPeers()...)
	}
	now := time.Now().Unix()
	ultraMu.Lock()
	for k, t := range ultraPeers {
		if t < now-20 {
			delete(ultraPeers, k)
			continue
		}
		out = append(out, ultraObservation{k, t})
	}
	ultraMu.Unlock()
	sshMgr.mu.Lock()
	defer sshMgr.mu.Unlock()
	for login, sessions := range sshMgr.sessions {
		for s := range sessions {
			out = append(out, ultraObservation{ultraSource{s.inboundId, login, s.srcIP}, now})
		}
	}
	return out
}

func remoteSessions() []ultraObservation {
	now := time.Now().Unix()
	var out []ultraObservation
	paths, _ := filepath.Glob("/var/run/openvpn/status-*-*.log")
	for _, path := range paths {
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() > 8<<20 || time.Since(info.ModTime()) > 15*time.Second {
			continue
		}
		fields := strings.Split(filepath.Base(path), "-")
		if len(fields) != 3 {
			continue
		}
		id, err := strconv.Atoi(fields[1])
		if err != nil {
			continue
		}
		body, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		out = append(out, openVPNPeers(string(body), id, now)...)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 1200*time.Millisecond)
	defer cancel()
	sockets, _ := filepath.Glob("/var/run/ocserv/occtl-*.sock")
	for _, sock := range sockets {
		id, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(filepath.Base(sock), "occtl-"), ".sock"))
		if err != nil || ctx.Err() != nil {
			continue
		}
		data, err := exec.CommandContext(ctx, daemonBin("occtl"), "-s", sock, "-j", "show", "users").Output()
		if err != nil {
			continue
		}
		var users []struct{ Username, IP, State string }
		if json.Unmarshal(data, &users) != nil {
			continue
		}
		for _, u := range users {
			if strings.EqualFold(u.State, "connected") && net.ParseIP(u.IP) != nil {
				out = append(out, ultraObservation{ultraSource{id, u.Username, u.IP}, now})
			}
		}
	}
	return out
}
func openVPNPeers(data string, id int, now int64) []ultraObservation {
	var out []ultraObservation
	for _, line := range strings.Split(data, "\n") {
		f := strings.Split(line, "\t")
		if len(f) < 10 || f[0] != "CLIENT_LIST" || f[1] != f[9] || f[1] == "" {
			continue
		}
		host, _, err := net.SplitHostPort(f[2])
		if err == nil && net.ParseIP(host) != nil {
			out = append(out, ultraObservation{ultraSource{id, f[1], host}, now})
		}
	}
	return out
}

var ultraRadius atomic.Pointer[RadiusService]

type ultraBinding struct {
	source ultraSource
	proto  string
}

// Called under s.mu on successful address allocation. An address recycled
// without a verified station must lose the old association immediately.
func (s *RadiusService) bindUltraStation(tunnel, proto string, id int, email, station string) {
	delete(s.ultraBindings, tunnel)
	if id <= 0 || email == "" || net.ParseIP(station) == nil {
		return
	}
	if s.ultraBindings == nil {
		s.ultraBindings = make(map[string]ultraBinding)
	}
	s.ultraBindings[tunnel] = ultraBinding{ultraSource{id, email, station}, proto}
}
func (s *RadiusService) radiusPeers() []ultraObservation {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []ultraObservation
	now := time.Now().Unix()
	for _, sess := range s.sessions {
		b, ok := s.ultraBindings[sess.ip]
		if !ok || b.proto != sess.protocol || b.source.ID != sess.inboundId || b.source.Login != sess.email {
			continue
		}
		out = append(out, ultraObservation{b.source, now})
	}
	return out
}
