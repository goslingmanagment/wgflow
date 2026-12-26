package main

import (
	"testing"
	"time"
)

// A fresh infrastructure handshake and a large transfer used to win over
// the actual app, or manufacture one when none was visible.
func TestActivityEvidence(t *testing.T) {
	end := time.Unix(1_800_000_000, 0)
	start := end.Add(-15 * time.Minute)
	type flow struct {
		age      int64
		host     string
		down, up uint64
		hello    bool
	}
	const m = 1 << 20
	for _, tc := range []struct {
		name                    string
		flows                   []flow
		wantKind, service, role string
		lastAge                 int64
	}{
		{"sync cannot drown app", []flow{{2, "p.icloud-content.com", 50, 350 * m, true}, {1, "www.deepl.com", 280000, 80000, true}, {0, "push.apple.com", 500, 100, true}}, "app", "DeepL", "", 1},
		{"volume alone is not use", []flow{{0, "updates.cdn-apple.com", 500 * m, 6000, true}}, "background", "Apple", roleUpdate, 0},
		{"notifications and analytics", []flow{{0, "courier.push.apple.com", 14000, 500, true}, {0, "api.adjust.com", 500, 400, true}}, "background", "Apple Push", rolePush, 0},
		{"apple cannot identify an app", []flow{{0, "gateway.icloud.com", 12 * m, 500, true}}, "unclear", "iCloud", "", 0},
		{"tiny requests are inconclusive", []flow{{0, "chatgpt.com", 500, 60, true}}, "unclear", "ChatGPT", "", 0},
		{"repeated modest transfers", []flow{{2, "chatgpt.com", 14000, 7000, true}, {1, "chatgpt.com", 14000, 7000, false}}, "app", "ChatGPT", "", 1},
		{"unrelated recent ping does not refresh old stream", []flow{{9, "a.googlevideo.com", 300 * m, 600, true}, {0, "a.googlevideo.com", 500, 30, true}}, "app", "YouTube", roleMedia, 9},
		{"recent app before old stream", []flow{{9, "a.googlevideo.com", 300 * m, 600, true}, {1, "chatgpt.com", 180000, 1000, true}}, "app", "ChatGPT", "", 1},
		{"never guess a bare IP", []flow{{0, "192.0.2.1", 300 * m, 100, false}}, "unclear", "", "", 0},
		{"later handshake cannot name earlier bytes", []flow{{5, "example.com", 20 * m, 0, false}, {0, "example.com", 100, 500, true}}, "unclear", "", "", 5},
		{"do not inherit another cached host", []flow{{1, "chatgpt.com", 3800000, 500, false}}, "unclear", "", "", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newActivityWindow(start, end)
			v := apiVerdict{}
			for _, f := range tc.flows {
				at := end.Add(-time.Duration(f.age) * time.Minute)
				a.add(RollupRow{Minute: at.Unix() / 60, Target: f.host, DownloadBytes: f.down, UploadBytes: f.up})
				if f.hello {
					a.observe(TLSRecord{ServerName: f.host, TS: at})
				}
				v.Evidence.TotalBytes += f.down + f.up
			}
			a.explain(&v, true)
			first := v.Activity.Items[0]
			if v.Activity.Kind != tc.wantKind || first.Service != tc.service || first.Role != tc.role || first.Last != end.Unix()-tc.lastAge*60 {
				t.Fatalf("got %+v (%s)", first, v.Activity.Kind)
			}
			if len(v.Reasons) == 0 {
				t.Fatal("missing reasons")
			}
			a.explain(&v, false)
			if v.Status != "unknown" || v.Activity.Kind != "unavailable" || len(v.Activity.Items) != 0 {
				t.Fatal("dead logger retained activity")
			}
		})
	}
}

func TestActivitySamePeerAcrossEndpoints(t *testing.T) {
	now := time.Now()
	at := now.Add(-time.Minute)
	logDir := t.TempDir()
	webTestWriteJSONL(t, logDir, "stats.json", RuntimeStats{UpdatedAt: now})
	recs := []FlowRecord{}
	for _, name := range []string{"a", "b"} {
		recs = append(recs, FlowRecord{TSEnd: at, Client: name, Domain: "www.youtube.com", RemotePort: 443, ClientDownloadBytes: 900000})
	}
	events := []any{TLSRecord{Client: "a", TS: at, RemotePort: 443, ServerName: "WWW.youtube.com."}}
	// The relevant signal must survive the small recent-sites display limit.
	for i := 0; i < 16; i++ {
		events = append(events, TLSRecord{Client: "a", TS: now, ServerName: "push.apple.com"})
	}
	webTestWriteJSONL(t, logDir, "tls.jsonl", events...)
	mux := webTestMux(&webServer{logDir: logDir, rollupPath: webTestRollup(t, recs)})
	check := func(name string, v *apiVerdict) {
		t.Helper()
		if v == nil || v.Activity == nil || len(v.Activity.Items) == 0 {
			t.Fatalf("missing evidence %+v", v)
		}
		if name == "a" && (v.Status != "active" || v.Activity.Items[0].Service != "YouTube") {
			t.Fatalf("missing own app: %+v", v)
		}
		if name == "b" && (v.Status != "unknown" || v.Activity.Items[0].Service != "") {
			t.Fatalf("cross-peer attribution: %+v", v)
		}
	}
	for _, path := range []string{"/api/clients", "/api/snapshot"} {
		var got struct{ Clients []apiClient }
		webTestGetJSON(t, mux, path+"?since=5m", &got)
		if len(got.Clients) != 2 {
			t.Fatalf("got %d clients", len(got.Clients))
		}
		for _, c := range got.Clients {
			check(c.Name, c.Verdict)
		}
	}
	for _, name := range []string{"a", "b"} {
		var detail apiClient
		webTestGetJSON(t, mux, "/api/clients/"+name+"?since=5m", &detail)
		check(name, detail.Verdict)
	}
	if newActivityWindow(now.Add(-time.Hour), now) != nil {
		t.Fatal("long window performed the detail pass")
	}
}

func TestActivityRequiresMatchingEndpoint(t *testing.T) {
	end := time.Unix(1_800_000_000, 0)
	start := end.Add(-5 * time.Minute)
	a := newActivityWindow(start, end)
	a.add(RollupRow{Minute: end.Unix() / 60, Target: "example.org", Proto: "udp", Port: 443, DownloadBytes: 2 << 20})
	for _, rec := range []TLSRecord{
		{TS: start, ServerName: "example.org", RemotePort: 443, Protocol: "tls"},
		{TS: start, ServerName: "example.org", RemotePort: 8443, Protocol: "quic"},
		{TS: end.Add(-31 * time.Minute), ServerName: "example.org", RemotePort: 443, Protocol: "quic"},
	} {
		a.observe(rec)
	}
	if g := a.groups()[0]; g.Service != "" {
		t.Fatal("unrelated connection supplied service")
	}
	a.observe(TLSRecord{TS: start.Add(-15 * time.Minute), ServerName: "example.org", RemotePort: 443, Protocol: "quic"})
	if g := a.groups()[0]; g.Service != "example.org" || g.Minutes != 1 || g.total() != 2<<20 {
		t.Fatal("established connection did not retain the correct label and window")
	}
}

func TestActivityLookbackDoesNotRefreshOlderSites(t *testing.T) {
	now := time.Now().Truncate(time.Minute)
	at := now.Add(-time.Minute)
	logDir := t.TempDir()
	webTestWriteJSONL(t, logDir, "stats.json", RuntimeStats{UpdatedAt: time.Now()})
	webTestWriteJSONL(t, logDir, "tls.jsonl",
		TLSRecord{Client: "a", TS: now.Add(-15 * time.Minute), RemotePort: 443, Protocol: "tls", ServerName: "chatgpt.com"},
		TLSRecord{Client: "a", TS: now.Add(-14 * time.Minute), RemotePort: 443, Protocol: "tls", ServerName: "api.adjust.com"},
	)
	mux := webTestMux(&webServer{logDir: logDir, rollupPath: webTestRollup(t, []FlowRecord{
		{Client: "a", TSEnd: at, Proto: "tcp", RemotePort: 443, Domain: "chatgpt.com", ClientDownloadBytes: 100 << 10},
		{Client: "a", TSEnd: at, Proto: "tcp", RemotePort: 443, RemoteIP: "192.0.2.1", ClientDownloadBytes: 400 << 10},
	})})
	var got struct{ Clients []apiClient }
	webTestGetJSON(t, mux, "/api/clients?since=5m", &got)
	if len(got.Clients) != 1 {
		t.Fatalf("expected one peer, got %d", len(got.Clients))
	}
	c := got.Clients[0]
	if c.CurrentService != "ChatGPT" || c.CurrentSite != "" || c.Verdict.Evidence.LastTLS != nil || c.Verdict.Evidence.SDKHits != 0 {
		t.Fatalf("older context changed the selected interval: %+v", c)
	}
	if a := c.Verdict.Activity; a == nil || a.Unattributed != 400<<10 || a.Items[0].Down != 100<<10 {
		t.Fatalf("unassigned transfer credited to confirmed service: %+v", a)
	}
}

func TestActivitySparseTrafficDoesNotTriggerSession(t *testing.T) {
	end := time.Unix(1_800_000_000, 0)
	start := end.Add(-15 * time.Minute)
	a := newActivityWindow(start, end)
	v := apiVerdict{}
	for n := int64(0); n < 15; n++ {
		a.add(RollupRow{Minute: start.Unix()/60 + n, Target: "chatgpt.com", DownloadBytes: 8 << 10})
		v.Evidence.TotalBytes += 8 << 10
	}
	a.observe(TLSRecord{TS: start, ServerName: "chatgpt.com"})
	a.explain(&v, true)
	if v.Activity.Kind != "unclear" {
		t.Fatal("sparse keepalives were promoted to an app")
	}
	v.Evidence.TotalBytes++
	a.explain(&v, true)
	if v.Activity.Kind != "unclear" || len(v.Activity.Items) != 0 {
		t.Fatal("unreconciled totals identified an app")
	}
}
