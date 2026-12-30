package main

import (
	"context"
	"homelab-agent/internal/config"
	"homelab-agent/internal/deco"
	"homelab-agent/internal/sysx"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type asusLease struct {
	MAC      string
	IP       string
	Hostname string
}

type asusNeigh struct {
	IP        string
	MAC       string
	Reachable bool
	Failed    bool
}

type asusWANInfo struct {
	IP      string
	Proto   string
	Gateway string
	Ifname  string
	RxBytes uint64
	TxBytes uint64
	HasDev  bool
}

type asusSnapshot struct {
	SampledAt   time.Time
	WAN         asusWANInfo
	Leases      []asusLease
	Neighbors   []asusNeigh
	CustomNames map[string]string // UPPER MAC -> custom label from nvram custom_clientlist
	Radios      []RadioTelemetry
}

type asusStaBytes struct {
	ts  time.Time
	rxB uint64
	txB uint64
}

type asusCollectorState struct {
	snap        asusSnapshot
	prevWANTime time.Time
	prevWANRx   uint64
	prevWANTx   uint64
	prevSta     map[string]asusStaBytes
}

func asusSSHArgs(ap config.APNode, script string, connectTimeoutSec int) []string {
	if connectTimeoutSec <= 0 {
		connectTimeoutSec = 3
	}
	sshDir := apSSHStateDir()
	knownHosts := filepath.Join(sshDir, "known_hosts")
	controlPath := filepath.Join(sshDir, "asus-ctrl-%C")
	host := ap.SSHHost
	if host == "" {
		host = ap.IP
	}
	user := ap.SSHUser
	if user == "" {
		user = "admin"
	}
	return []string{
		"-o", "ControlMaster=auto",
		"-o", "ControlPersist=300",
		"-o", "ControlPath=" + controlPath,
		"-o", "ServerAliveInterval=15",
		"-o", "ServerAliveCountMax=2",
		"-o", "BatchMode=yes",
		"-o", "StrictHostKeyChecking=accept-new",
		"-o", "UserKnownHostsFile=" + knownHosts,
		"-o", "ConnectTimeout=" + strconv.Itoa(connectTimeoutSec),
		"-i", ap.SSHKeyPath,
		user + "@" + host,
		script,
	}
}

const asusPollScript = `
echo "===WAN==="
echo "ip=$(nvram get wan0_ipaddr 2>/dev/null)"
echo "proto=$(nvram get wan0_proto 2>/dev/null)"
echo "gw=$(nvram get wan0_gateway 2>/dev/null)"
wdev=$(nvram get wan0_gw_ifname 2>/dev/null)
[ -z "$wdev" ] && wdev=$(nvram get wan0_ifname 2>/dev/null)
echo "dev=$wdev"
awk -v d="$wdev" '$1 == d":" {print "bytes=" $2 " " $10}' /proc/net/dev 2>/dev/null
echo "===LEASES==="
cat /var/lib/misc/dnsmasq.leases 2>/dev/null
echo "===NEIGH==="
ip -4 neigh show 2>/dev/null
echo "===CUSTOM==="
nvram get custom_clientlist 2>/dev/null
echo ""
echo "===RADIOS==="
for r in wl0 wl1 wl2; do
  if [ -d "/sys/class/net/$r" ]; then
    echo "---RADIO:$r---"
    echo "noise=$(wl -i $r noise 2>/dev/null)"
    wl -i $r status 2>/dev/null | grep -E "Channel:|Chanspec:|Primary channel:|RSSI:|noise:"
  fi
done
echo "===WL==="
for i in $(ls /sys/class/net/ 2>/dev/null | grep '^wl'); do
  a=$(wl -i "$i" assoclist 2>/dev/null)
  [ -z "$a" ] && continue
  s=$(wl -i "$i" ssid 2>/dev/null)
  echo "---IF:$i|$s---"
  for m in $(echo "$a" | awk '{print $2}'); do
    echo "+++STA:$m+++"
    wl -i "$i" sta_info "$m" 2>/dev/null | grep -E "in network|tx total bytes:|rx data bytes:|rate of last tx pkt:|rate of last rx pkt:|smoothed rssi:|per antenna noise floor:|Max Rate"
  done
done
`

var (
	reAsusSSID       = regexp.MustCompile(`Current SSID:\s*"([^"]*)"`)
	reAsusRateKbps   = regexp.MustCompile(`(\d+)\s*kbps`)
	reAsusMaxRate    = regexp.MustCompile(`Max Rate\s*=\s*(\d+)\s*Mbps`)
	reAsusInNetwork  = regexp.MustCompile(`in network\s+(\d+)\s+seconds`)
	reAsusChannel    = regexp.MustCompile(`Primary channel:\s*(\d+)`)
	reAsusChanspecBW = regexp.MustCompile(`(\d+)MHz`)
)

func classifyAsusIface(ap config.APNode, ifname, ssid string) (uplink, band, outSSID string) {
	uplink = ap.ID
	if uplink == "" {
		uplink = "asus-main"
	}
	outSSID = strings.TrimSpace(ssid)
	lowerSSID := strings.ToLower(outSSID)
	switch {
	case strings.Contains(lowerSSID, "iot"):
		band = "iot"
	case strings.HasPrefix(ifname, "wl1"):
		band = "5g"
	case strings.HasPrefix(ifname, "wl2"):
		band = "5g"
	default:
		band = "2.4g"
	}
	if outSSID == "" {
		if band == "5g" {
			outSSID = "WLAN 5G"
		} else {
			outSSID = "WLAN 2.4G"
		}
	}
	return uplink, band, outSSID
}

func parseAsusCustomClientList(raw string) map[string]string {
	out := make(map[string]string)
	// Format: <Name>MAC>0>0>>>>><Name2>MAC2>...
	for _, entry := range strings.Split(raw, "<") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		parts := strings.Split(entry, ">")
		if len(parts) < 2 {
			continue
		}
		name := strings.TrimSpace(parts[0])
		mac := strings.ToUpper(strings.TrimSpace(parts[1]))
		if name == "" || len(mac) != 17 {
			continue
		}
		out[mac] = name
	}
	return out
}

func parseAsusPollOutput(ap config.APNode, raw string, now time.Time, prevSta map[string]asusStaBytes) (asusSnapshot, map[string]apClientInfo, map[string]asusStaBytes) {
	snap := asusSnapshot{
		SampledAt:   now,
		CustomNames: make(map[string]string),
	}
	clients := make(map[string]apClientInfo)
	nextSta := make(map[string]asusStaBytes)

	sections := make(map[string]string)
	curSec := ""
	var buf strings.Builder
	flush := func() {
		if curSec != "" {
			sections[curSec] = buf.String()
		}
		buf.Reset()
	}
	for _, line := range strings.Split(raw, "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "===") && strings.HasSuffix(trim, "===") && len(trim) > 6 {
			flush()
			curSec = strings.TrimSuffix(strings.TrimPrefix(trim, "==="), "===")
			continue
		}
		buf.WriteString(line)
		buf.WriteByte('\n')
	}
	flush()

	// 1. WAN
	for _, line := range strings.Split(sections["WAN"], "\n") {
		line = strings.TrimSpace(line)
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		switch k {
		case "ip":
			snap.WAN.IP = v
		case "proto":
			snap.WAN.Proto = v
		case "gw":
			snap.WAN.Gateway = v
		case "dev":
			snap.WAN.Ifname = v
		case "bytes":
			f := strings.Fields(v)
			if len(f) >= 2 {
				rx, err1 := strconv.ParseUint(f[0], 10, 64)
				tx, err2 := strconv.ParseUint(f[1], 10, 64)
				if err1 == nil && err2 == nil {
					snap.WAN.RxBytes = rx
					snap.WAN.TxBytes = tx
					snap.WAN.HasDev = true
				}
			}
		}
	}

	// 2. Custom names
	snap.CustomNames = parseAsusCustomClientList(sections["CUSTOM"])

	// 3. Leases
	for _, line := range strings.Split(sections["LEASES"], "\n") {
		f := strings.Fields(line)
		if len(f) < 4 || strings.EqualFold(f[0], "duid") {
			continue
		}
		mac := strings.ToUpper(f[1])
		if len(mac) != 17 {
			continue
		}
		host := f[3]
		if host == "*" {
			host = ""
		}
		snap.Leases = append(snap.Leases, asusLease{MAC: mac, IP: f[2], Hostname: host})
	}

	// 4. Neighbors
	for _, line := range strings.Split(sections["NEIGH"], "\n") {
		f := strings.Fields(line)
		if len(f) < 4 {
			continue
		}
		ip := f[0]
		state := strings.ToUpper(f[len(f)-1])
		mac := ""
		for i := 0; i < len(f)-1; i++ {
			if f[i] == "lladdr" {
				mac = strings.ToUpper(f[i+1])
				break
			}
		}
		if mac == "" {
			continue
		}
		snap.Neighbors = append(snap.Neighbors, asusNeigh{
			IP:        ip,
			MAC:       mac,
			Reachable: state == "REACHABLE" || state == "DELAY" || state == "PROBE",
			Failed:    state == "FAILED" || state == "INCOMPLETE",
		})
	}

	// 5. Radios noise & channel metadata
	radioByIf := make(map[string]*RadioTelemetry)
	radioOrder := make([]string, 0, 3)
	var curRadio *RadioTelemetry
	for _, line := range strings.Split(sections["RADIOS"], "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "---RADIO:") && strings.HasSuffix(trim, "---") {
			ifn := strings.TrimSuffix(strings.TrimPrefix(trim, "---RADIO:"), "---")
			band := "2.4GHz"
			if ifn == "wl1" || ifn == "wl2" {
				band = "5GHz"
			}
			r := &RadioTelemetry{
				Iface: ifn,
				Band:  band,
				SSID:  ap.Name,
			}
			radioByIf[ifn] = r
			radioOrder = append(radioOrder, ifn)
			curRadio = r
			continue
		}
		if curRadio == nil {
			continue
		}
		if v, ok := strings.CutPrefix(trim, "noise="); ok {
			if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n < 0 {
				curRadio.NoiseFloorDbm = n
			}
			continue
		}
		if m := reAsusChannel.FindStringSubmatch(trim); len(m) == 2 {
			if ch, err := strconv.Atoi(m[1]); err == nil && ch > 0 {
				curRadio.Channel = ch
				if mhz := wifiChannelToFreqMHz(ch); mhz > 0 {
					curRadio.FreqGHz = strconv.FormatFloat(float64(mhz)/1000.0, 'f', 3, 64)
				}
			}
		}
		if strings.Contains(trim, "Chanspec:") {
			if m := reAsusChanspecBW.FindStringSubmatch(trim); len(m) == 2 {
				if bw, err := strconv.Atoi(m[1]); err == nil {
					curRadio.WidthMHz = bw
				}
			}
		}
	}

	// 6. Wireless stations
	curIf := ""
	curSSID := ""
	curMAC := ""
	var curInfo apClientInfo
	var curTxB, curRxB uint64
	var curNoise int
	commitSta := func() {
		if curMAC == "" || curIf == "" {
			return
		}
		// Note: From AP's perspective, AP tx = client download (RxMbps), AP rx = client upload (TxMbps)
		if curInfo.SignalDbm < 0 && curNoise < 0 {
			curInfo.SNR = curInfo.SignalDbm - curNoise
		}
		curInfo.TotalRxGB = round2(float64(curTxB) / (1024 * 1024 * 1024))
		curInfo.TotalTxGB = round2(float64(curRxB) / (1024 * 1024 * 1024))
		if prev, ok := prevSta[curMAC]; ok {
			dt := now.Sub(prev.ts).Seconds()
			if dt > 0.5 && dt <= 60 {
				if curTxB >= prev.rxB {
					curInfo.RxMbps = round4(float64(curTxB-prev.rxB) * 8.0 / 1e6 / dt)
				}
				if curRxB >= prev.txB {
					curInfo.TxMbps = round4(float64(curRxB-prev.txB) * 8.0 / 1e6 / dt)
				}
			}
		}
		nextSta[curMAC] = asusStaBytes{ts: now, rxB: curTxB, txB: curRxB}
		if cn := snap.CustomNames[curMAC]; cn != "" {
			curInfo.Hostname = cn
		}
		clients[curMAC] = curInfo
		// Count station on parent radio
		parentIf := strings.SplitN(curIf, ".", 2)[0]
		if r := radioByIf[parentIf]; r != nil {
			r.ClientsCount++
			if r.SSID == ap.Name || r.SSID == "" {
				r.SSID = curInfo.SSID
			}
		}
		curMAC = ""
	}

	for _, line := range strings.Split(sections["WL"], "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "---IF:") && strings.HasSuffix(trim, "---") {
			commitSta()
			body := strings.TrimSuffix(strings.TrimPrefix(trim, "---IF:"), "---")
			ifn, rawSSID, _ := strings.Cut(body, "|")
			curIf = strings.TrimSpace(ifn)
			curSSID = ""
			if m := reAsusSSID.FindStringSubmatch(rawSSID); len(m) == 2 {
				curSSID = m[1]
			}
			continue
		}
		if strings.HasPrefix(trim, "+++STA:") && strings.HasSuffix(trim, "+++") {
			commitSta()
			curMAC = strings.ToUpper(strings.TrimSuffix(strings.TrimPrefix(trim, "+++STA:"), "+++"))
			uplink, band, ssid := classifyAsusIface(ap, curIf, curSSID)
			curInfo = apClientInfo{
				Ifname:     curIf,
				UplinkNode: uplink,
				Band:       band,
				SSID:       ssid,
				Online:     true,
			}
			curTxB, curRxB = 0, 0
			parentIf := strings.SplitN(curIf, ".", 2)[0]
			if r := radioByIf[parentIf]; r != nil && r.NoiseFloorDbm < 0 {
				curNoise = r.NoiseFloorDbm
			} else {
				curNoise = -92
			}
			continue
		}
		if curMAC == "" {
			continue
		}
		switch {
		case strings.Contains(trim, "in network"):
			if m := reAsusInNetwork.FindStringSubmatch(trim); len(m) == 2 {
				curInfo.UptimeSec, _ = strconv.ParseInt(m[1], 10, 64)
			}
		case strings.HasPrefix(trim, "tx total bytes:"):
			curTxB, _ = strconv.ParseUint(strings.TrimSpace(strings.TrimPrefix(trim, "tx total bytes:")), 10, 64)
		case strings.HasPrefix(trim, "rx data bytes:"):
			curRxB, _ = strconv.ParseUint(strings.TrimSpace(strings.TrimPrefix(trim, "rx data bytes:")), 10, 64)
		case strings.HasPrefix(trim, "smoothed rssi:"):
			curInfo.SignalDbm, _ = strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(trim, "smoothed rssi:")))
		case strings.HasPrefix(trim, "per antenna noise floor:"):
			fields := strings.Fields(strings.TrimPrefix(trim, "per antenna noise floor:"))
			if len(fields) > 0 {
				if n, err := strconv.Atoi(fields[0]); err == nil && n < 0 {
					curNoise = n
				}
			}
		case strings.HasPrefix(trim, "rate of last tx pkt:") || strings.HasPrefix(trim, "rate of last rx pkt:"):
			if m := reAsusRateKbps.FindStringSubmatch(trim); len(m) == 2 {
				if kbps, err := strconv.Atoi(m[1]); err == nil && kbps > 0 {
					mbps := kbps / 1000
					if mbps > curInfo.LinkSpeedMbps {
						curInfo.LinkSpeedMbps = mbps
					}
				}
			}
		case strings.HasPrefix(trim, "Max Rate"):
			if curInfo.LinkSpeedMbps == 0 {
				if m := reAsusMaxRate.FindStringSubmatch(trim); len(m) == 2 {
					curInfo.LinkSpeedMbps, _ = strconv.Atoi(m[1])
				}
			}
		}
	}
	commitSta()

	for _, ifn := range radioOrder {
		if r := radioByIf[ifn]; r != nil && r.Channel > 0 {
			snap.Radios = append(snap.Radios, *r)
		}
	}
	return snap, clients, nextSta
}

func (a *Agent) asusPoller() {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		start := time.Now()
		a.pollAsus()
		done := time.Now()
		pause := 30 * time.Second
		if a.uiActive() {
			pause = 5 * time.Second
		}
		if took := done.Sub(start); took > pause {
			pause = took
		}
		for wait := true; wait; {
			select {
			case <-a.life.ctx.Done():
				return
			case now := <-ticker.C:
				wait = now.Sub(done) < pause
			}
		}
	}
}

func (a *Agent) pollAsus() {
	site := a.siteConfig()
	ap, ok := site.AsusAP()
	if !ok || ap.SSHKeyPath == "" {
		return
	}
	if _, err := os.Stat(ap.SSHKeyPath); err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(a.life.ctx, 6*time.Second)
	defer cancel()

	out, err := sysx.Command(ctx, "/usr/bin/ssh", asusSSHArgs(ap, asusPollScript, 3)...).Output()
	if err != nil || len(out) == 0 {
		a.applyAPClients(nil, deco.Failed, false)
		return
	}

	now := time.Now()
	a.wireless.mu.Lock()
	prevSta := a.wireless.asus.prevSta
	a.wireless.mu.Unlock()

	snap, clients, nextSta := parseAsusPollOutput(ap, string(out), now, prevSta)

	a.wireless.mu.Lock()
	a.wireless.asus.snap = snap
	a.wireless.asus.prevSta = nextSta
	if len(snap.Radios) > 0 {
		a.wireless.cachedRadios = snap.Radios
		a.wireless.radiosChecked = now
		a.wireless.radiosSampled = now
		a.wireless.radiosUpdatedAt = now.In(cstZone).Format("15:04:05")
	}
	a.wireless.mu.Unlock()

	// Update WAN rates in side-router mode when ASUS reports real WAN counters.
	if isSideRouterMode() && snap.WAN.HasDev {
		a.rates.mu.Lock()
		if !a.wireless.asus.prevWANTime.IsZero() {
			dt := now.Sub(a.wireless.asus.prevWANTime).Seconds()
			if dt > 0.2 && dt <= 60 {
				nextRates := appendRate(a.rates.wanRates, now, dt, snap.WAN.TxBytes, snap.WAN.RxBytes, a.wireless.asus.prevWANTx, a.wireless.asus.prevWANRx)
				if len(nextRates) > 0 {
					a.rates.wanRates = nextRates
					a.rates.wanRatePending = false
				}
			}
		}
		a.wireless.asus.prevWANTime = now
		a.wireless.asus.prevWANRx = snap.WAN.RxBytes
		a.wireless.asus.prevWANTx = snap.WAN.TxBytes
		a.rates.mu.Unlock()
	}

	a.applyAPClients(clients, deco.OK, false)
}

const asusFastWANScript = `wdev=$(nvram get wan0_gw_ifname 2>/dev/null); [ -z "$wdev" ] && wdev=$(nvram get wan0_ifname 2>/dev/null); awk -v d="$wdev" '$1 == d":" {print $2 " " $10}' /proc/net/dev 2>/dev/null`

// asusWANPoller samples the upstream ASUS WAN interface every 2s while the UI
// is active (reusing the ControlMaster SSH socket, ~20ms per call) so the live
// throughput chart and headline rates update in real time.
func (a *Agent) asusWANPoller() {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-a.life.ctx.Done():
			return
		case <-ticker.C:
			if !isSideRouterMode() || !a.uiActive() {
				continue
			}
			a.pollAsusFastWAN()
		}
	}
}

func (a *Agent) pollAsusFastWAN() {
	site := a.siteConfig()
	ap, ok := site.AsusAP()
	if !ok || ap.SSHKeyPath == "" {
		return
	}
	ctx, cancel := context.WithTimeout(a.life.ctx, 2*time.Second)
	defer cancel()
	out, err := sysx.Command(ctx, "/usr/bin/ssh", asusSSHArgs(ap, asusFastWANScript, 2)...).Output()
	if err != nil {
		return
	}
	f := strings.Fields(string(out))
	if len(f) < 2 {
		return
	}
	rxB, err1 := strconv.ParseUint(f[0], 10, 64)
	txB, err2 := strconv.ParseUint(f[1], 10, 64)
	if err1 != nil || err2 != nil {
		return
	}
	now := time.Now()
	a.rates.mu.Lock()
	if !a.wireless.asus.prevWANTime.IsZero() {
		dt := now.Sub(a.wireless.asus.prevWANTime).Seconds()
		if dt > 0.2 && dt <= 60 {
			nextRates := appendRate(a.rates.wanRates, now, dt, txB, rxB, a.wireless.asus.prevWANTx, a.wireless.asus.prevWANRx)
			if len(nextRates) > 0 {
				a.rates.wanRates = nextRates
				a.rates.wanRatePending = false
			}
		}
	}
	a.wireless.asus.prevWANTime = now
	a.wireless.asus.prevWANRx = rxB
	a.wireless.asus.prevWANTx = txB
	a.rates.mu.Unlock()
}

func (a *Agent) snapshotAsus() asusSnapshot {
	a.wireless.mu.Lock()
	defer a.wireless.mu.Unlock()
	return a.wireless.asus.snap
}
