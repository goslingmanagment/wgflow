package main

import (
	"context"
	"encoding/json"
	"net"
	"sort"
	"strings"
	"time"

	bolt "go.etcd.io/bbolt"
)

// Recognition is a read-time view of a short window. No capture, schema or
// retention changes. Keep day views on the compact totals path.
const (
	activityMaxWindow   = 30 * time.Minute
	activityMaxHosts    = 2048
	activityMaxItems    = 5
	activityLightMinute = 16 << 10
)

type apiActivity struct {
	Kind         string         `json:"kind"`  // app, background, unclear, silent, unavailable
	Items        []activityItem `json:"items"` // primary first; counts cover just these endpoints
	Unattributed uint64         `json:"unattributed_bytes"`
}

type activityItem struct {
	Kind      string   `json:"kind"`
	Service   string   `json:"service"`
	Role      string   `json:"role,omitempty"`
	Host      string   `json:"host,omitempty"` // largest corroborated host in this group
	Direction string   `json:"direction,omitempty"`
	Down      uint64   `json:"down"`
	Up        uint64   `json:"up"`
	Minutes   int      `json:"minutes"`
	Last      int64    `json:"last"` // unix seconds, last relevant minute
	Series    []uint64 `json:"series"`
}

type activityPoint struct {
	minute   int64
	down, up uint64
}

type activityHost struct {
	firstHello int64
	samples    []activityPoint
}

type activityEndpoint struct {
	host string
	port uint16
	udp  bool
}

type activityWindow struct {
	from, to, helloFrom time.Time
	hosts               map[activityEndpoint]*activityHost
}

func newActivityWindow(from, to time.Time) *activityWindow {
	if to.Before(from) || to.Sub(from) > activityMaxWindow {
		return nil
	}
	// Established connections may outlive the selected interval. Earlier
	// handshakes only confirm names and never count as recent traffic.
	helloFrom := to.Add(-activityMaxWindow)
	return &activityWindow{from: from, to: to, helloFrom: helloFrom.Truncate(time.Minute), hosts: make(map[activityEndpoint]*activityHost)}
}

// Collect only per-minute bytes. No live DNS/PTR lookups. Keep unlabelled
// addresses together, including the overflow bin, instead of guessing apps
// from an ASN. A high-cardinality peer degrades to "unidentified" at the cap.
func (a *activityWindow) add(row RollupRow) {
	if a == nil || row.DownloadBytes+row.UploadBytes == 0 || row.Minute < a.from.Unix()/60 || row.Minute > a.to.Unix()/60 {
		return
	}
	target := activityEndpoint{normalizeHost(row.Target), row.Port, row.Proto == "udp"}
	switch {
	case row.Port == 53 || row.Port == 853:
		target = activityEndpoint{host: ":resolver"}
	case target.host == overflowRemoteIP || !strings.Contains(target.host, ".") || net.ParseIP(target.host) != nil || len(target.host) > 253:
		target = activityEndpoint{}
	case len(a.hosts) >= activityMaxHosts && a.hosts[target] == nil:
		target = activityEndpoint{}
	}
	h := a.hosts[target]
	if h == nil {
		h = &activityHost{}
		a.hosts[target] = h
	}
	n := len(h.samples)
	if n == 0 || h.samples[n-1].minute != row.Minute {
		h.samples = append(h.samples, activityPoint{minute: row.Minute})
	}
	p := &h.samples[len(h.samples)-1]
	p.down += row.DownloadBytes
	p.up += row.UploadBytes
}

// The historical flow cache can reuse another device's name for a shared
// address. Require an exact, same-peer TLS/QUIC SNI or HTTP Host no later
// than the minute being attributed. DNS, owners and recent unrelated names
// are never enough to name a service here.
func (a *activityWindow) observe(rec TLSRecord) {
	if a == nil || rec.TS.Before(a.helloFrom) || rec.TS.After(a.to) || rec.ServerName == "" {
		return
	}
	h := a.hosts[activityEndpoint{normalizeHost(rec.ServerName), rec.RemotePort, rec.Protocol == "quic"}]
	if h == nil {
		return
	}
	m := rec.TS.Unix() / 60
	if h.firstHello == 0 || m < h.firstHello {
		h.firstHello = m
	}
}

func scanActivity(ctx context.Context, tx *bolt.Tx, clients map[string]*snapClient, from, to time.Time) error {
	if to.Sub(from) > activityMaxWindow || len(clients) == 0 {
		return nil
	}
	for _, sc := range clients {
		sc.activity = newActivityWindow(from, to)
	}
	return scanMinuteKeyRange(ctx, tx, rollupBucket, from.Unix()/60, to.Unix()/60, func(m int64, key string, v []byte) {
		name, _, ok := strings.Cut(key, "\t")
		sc := clients[name]
		if !ok || sc == nil {
			return
		}
		var row RollupRow
		if json.Unmarshal(v, &row) == nil && row.Client == name && row.Minute == m {
			sc.activity.add(row)
		}
	})
}

type activityKey struct{ service, role string }
type activityGroup struct {
	activityItem
	hostBytes     uint64
	strongMinutes int
	lastStrong    int64
}

func (g *activityGroup) total() uint64 { return g.Down + g.Up }

func (a *activityWindow) groups() []*activityGroup {
	byKey := map[activityKey]*activityGroup{}
	start := a.from.Unix() / 60
	n := int(a.to.Unix()/60 - start + 1)
	for endpoint, h := range a.hosts {
		host := endpoint.host
		var key activityKey
		if host == ":resolver" {
			key = activityKey{"DNS", roleDNS}
		} else if h.firstHello != 0 {
			key = activityKey{targetService(host), targetRole(host)}
		}
		var confirmed uint64
		for _, p := range h.samples {
			k := key
			if h.firstHello > p.minute {
				k = activityKey{}
			}
			g := byKey[k]
			if g == nil {
				g = &activityGroup{activityItem: activityItem{Service: k.service, Role: k.role, Series: make([]uint64, n)}}
				byKey[k] = g
			}
			g.Down += p.down
			g.Up += p.up
			g.Series[p.minute-start] += p.down + p.up
			if k.service != "" && h.firstHello != 0 {
				confirmed += p.down + p.up
			}
		}
		if confirmed != 0 {
			g := byKey[key]
			if confirmed > g.hostBytes || (confirmed == g.hostBytes && host < g.Host) {
				g.Host = host
				g.hostBytes = confirmed
			}
		}
	}
	out := make([]*activityGroup, 0, len(byKey))
	for _, g := range byKey {
		g.Direction = directionHint(g.Up, g.Down)
		for i, b := range g.Series {
			if b == 0 {
				continue
			}
			g.Minutes++
			g.Last = (start + int64(i)) * 60
			if b >= activityLightMinute {
				g.strongMinutes++
				g.lastStrong = g.Last
			}
		}
		out = append(out, g)
	}
	return out
}

func (g *activityGroup) kind() string {
	// A certificate check, update or cloud sync can be larger than any app.
	// A generic shared edge or relay tells us too little to call even "background".
	switch g.Role {
	case roleAds, roleTelemetry, roleDNS, rolePush, roleSync, roleSystem, roleUpdate:
		return "background"
	case roleProxy, roleCDN:
		return "unclear"
	}
	switch g.Service {
	case "", "Apple", "Google", "Google APIs", "iCloud", "Yandex", "Instagram/Facebook":
		return "unclear"
	}
	if g.strongMinutes >= 2 || (g.strongMinutes >= 1 && g.total() >= significantMinuteBytes) {
		return "app"
	}
	return "unclear"
}

// Meaningful traffic in the last three minute buckets outranks a bulky old
// transfer. A lone keepalive cannot make an earlier session current again.
func (a *activityWindow) explain(v *apiVerdict, healthy bool) {
	if a == nil {
		return
	}
	act := &apiActivity{Items: []activityItem{}}
	v.Activity = act
	if !healthy {
		act.Kind = "unavailable"
		v.Status, v.Confidence, v.Reasons = "unknown", "low", []string{"Нет свежей статистики сборщика"}
		return
	}
	if v.Evidence.TotalBytes == 0 {
		if v.Evidence.LastTLS != nil && !v.Evidence.LastTLS.Before(a.from) && !v.Evidence.LastTLS.After(a.to) {
			act.Kind = "unclear"
			v.Status, v.Confidence, v.Reasons = "unknown", "low", []string{"Замечено соединение, объём пока не учтён"}
		} else {
			act.Kind = "silent"
		}
		return
	}
	groups := a.groups()
	var accounted uint64
	for _, g := range groups {
		accounted += g.total()
		if g.Service == "" {
			act.Unattributed += g.total()
		}
	}
	if accounted != v.Evidence.TotalBytes {
		act.Unattributed = v.Evidence.TotalBytes
		act.Kind = "unclear"
		v.Status, v.Confidence, v.Reasons = "unknown", "low", []string{"Сумма по адресам не совпала с общим объёмом"}
		return
	}
	// Compare like-for-like buckets. Prefer a substantive app over background
	// chatter, and report unknown traffic when no app clears the threshold.
	sort.Slice(groups, func(i, j int) bool {
		x, y := groups[i], groups[j]
		appX, appY := x.kind() == "app", y.kind() == "app"
		if appX != appY {
			return appX
		}
		if appX {
			threshold := (a.to.Unix()/60 - 2) * 60
			hotX, hotY := x.lastStrong >= threshold, y.lastStrong >= threshold
			if hotX != hotY {
				return hotX
			}
		}
		if x.total() != y.total() {
			return x.total() > y.total()
		}
		if x.Service != y.Service {
			return x.Service < y.Service
		}
		return x.Role < y.Role
	})
	top := groups[0]
	act.Kind = top.kind()
	for _, g := range groups {
		g.Kind = g.kind()
		if g.kind() == "app" && g.lastStrong != 0 {
			g.Last = g.lastStrong
		}
		act.Items = append(act.Items, g.activityItem)
		if len(act.Items) == activityMaxItems {
			break
		}
	}
	switch act.Kind {
	case "app":
		v.Status, v.Confidence = "active", "medium"
		v.Reasons = []string{"Домен и порт подтверждены соединением этого профиля", "От 16 КиБ за минуту и 100 КиБ суммарно либо по 16 КиБ в двух минутах"}
		if top.strongMinutes >= 2 {
			v.Confidence = "high"
		}
	case "background":
		v.Status, v.Confidence = "likely-background", "medium"
		v.Reasons = []string{"Самый крупный поток относится к служебным соединениям. Они могут работать автоматически"}
	default:
		v.Status, v.Confidence = "unknown", "low"
		switch {
		case top.Service == "":
			v.Reasons = []string{"Нет совпадения домена потока с соединениями этого профиля"}
		case top.strongMinutes == 0 || top.total() < significantMinuteBytes && top.strongMinutes < 2:
			v.Reasons = []string{"Соединение с сервисом есть, данных для оценки активности мало"}
		default:
			v.Reasons = []string{"Общий сервис или узел доставки. Приложение определить нельзя"}
		}
	}
}
