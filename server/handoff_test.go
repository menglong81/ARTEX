package server

import (
	"fmt"
	"testing"
	"time"

	"github.com/Autumn-27/artex/db"
)

func openHandoffTestServer(t *testing.T) (*Server, *db.DB) {
	t.Helper()
	dsn, _, err := db.DSN()
	if err != nil {
		t.Skipf("no database config (%v) — skipping", err)
	}
	pg, err := db.Open(dsn)
	if err != nil {
		t.Skipf("postgres unavailable (%v) — skipping", err)
	}
	t.Cleanup(func() { pg.Close() })
	return &Server{m: &Manager{pg: pg, assets: pg.Assets()}}, pg
}

func TestHandoffHostIPDomainUsesKnownAssetIP(t *testing.T) {
	s, pg := openHandoffTestServer(t)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	host := "handoff-ip-" + suffix + ".example.test"
	ip := "203.0.113.10"
	shellURL := "http://" + host + "/shell"

	if _, err := s.m.Assets().UpsertSubdomain(db.UpsertSubdomainReq{
		Domain: host, RecordType: "A", RecordValue: []string{ip},
	}); err != nil {
		t.Fatalf("写入 subdomain 失败: %v", err)
	}
	endpointID, err := s.m.Assets().UpsertEndpoint(db.UpsertEndpointReq{
		URL: shellURL, Method: "POST",
	})
	if err != nil {
		t.Fatalf("写入 endpoint 失败: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pg.Exec(`DELETE FROM assets WHERE domain = $1 OR url = $2 OR ip = $3`, host, shellURL, ip)
	})

	assets, err := s.m.Assets().GetByIDs([]int64{endpointID})
	if err != nil || len(assets) != 1 {
		t.Fatalf("读取 endpoint 失败: %v %+v", err, assets)
	}
	if assets[0].IP != "" {
		t.Fatalf("前置条件失败: endpoint 不应自带 IP, 实得 %q", assets[0].IP)
	}

	got := s.handoffHostIP(&db.SessionRecord{URL: shellURL, HostAssetID: endpointID})
	if got != ip {
		t.Fatalf("域名会话应解析到已知主机 IP %s, 实得 %q", ip, got)
	}
}

func TestHandoffHostIPLiteralURL(t *testing.T) {
	s, pg := openHandoffTestServer(t)
	shellURL := "http://203.0.113.20:8080/shell"
	endpointID, err := s.m.Assets().UpsertEndpoint(db.UpsertEndpointReq{
		URL: shellURL, Method: "POST",
	})
	if err != nil {
		t.Fatalf("写入 endpoint 失败: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pg.Exec(`DELETE FROM assets WHERE id = $1 OR url = $2`, endpointID, shellURL)
	})

	got := s.handoffHostIP(&db.SessionRecord{URL: shellURL, HostAssetID: endpointID})
	if got != "203.0.113.20" {
		t.Fatalf("IP 字面量 URL 应直接返回主机 IP, 实得 %q", got)
	}
}

func TestHandoffHostIPUnknownDomain(t *testing.T) {
	s, pg := openHandoffTestServer(t)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	host := "handoff-unknown-" + suffix + ".example.test"
	shellURL := "http://" + host + "/shell"
	endpointID, err := s.m.Assets().UpsertEndpoint(db.UpsertEndpointReq{
		URL: shellURL, Method: "POST",
	})
	if err != nil {
		t.Fatalf("写入 endpoint 失败: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pg.Exec(`DELETE FROM assets WHERE domain = $1 OR url = $2`, host, shellURL)
	})

	got := s.handoffHostIP(&db.SessionRecord{URL: shellURL, HostAssetID: endpointID})
	if got != "" {
		t.Fatalf("未知域名且无资产 IP 时应无法确定立足点 IP, 实得 %q", got)
	}
}
