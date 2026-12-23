package db

import (
	"encoding/base64"
	"testing"
	"time"
)

// fakeRow 模拟一行 scan 结果（secret 列原样返回，不碰数据库）。
type fakeRow struct {
	id   int64
	enc  string
	err  error
	pass []any
}

func (f *fakeRow) Scan(dest ...any) error {
	if f.err != nil {
		return f.err
	}
	*(dest[0].(*int64)) = f.id
	*(dest[1].(*string)) = "http_phpcmd"
	*(dest[2].(*int64)) = 0
	*(dest[3].(*string)) = "http://x/"
	*(dest[4].(*string)) = f.enc
	*(dest[5].(*string)) = "phpcmd"
	*(dest[6].(*string)) = SessionAlive
	*(dest[7].(*int64)) = 36
	*(dest[8].(*int64)) = 0
	*(dest[9].(*time.Time)) = time.Now()
	*(dest[10].(*time.Time)) = time.Now()
	return nil
}

// 密钥变更后旧密文解不开。List 必须容忍：记录照常返回并带 SecretUnreadable，
// 否则整个会话台账接口 500、页面显示"暂无会话"，操作者根本看不出是密钥问题。
func TestSessionListToleratesUndecryptableSecret(t *testing.T) {
	// 用密钥 A 加密一条 secret。
	a := NewSessionStore(nil, []byte("key-A"))
	enc, err := a.encrypt([]byte(`{"password":"x"}`))
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	// 用密钥 B 的 store 去读。
	b := NewSessionStore(nil, []byte("key-B"))
	row := &fakeRow{id: 1, enc: enc}

	rec, err := b.scanRow(row, true)
	if err != nil {
		t.Fatalf("tolerant scan should not fail, got %v", err)
	}
	if rec.SecretUnreadable == "" {
		t.Fatal("want SecretUnreadable set when decryption fails")
	}
	if rec.Secret != nil {
		t.Fatalf("want Secret nil for unreadable record, got %s", rec.Secret)
	}
	if rec.ID != 1 || rec.Status != SessionAlive {
		t.Errorf("metadata should survive: id=%d status=%s", rec.ID, rec.Status)
	}

	// Get 路径（strict）必须报错：要执行的会话必须真的可用。
	if _, err := b.scanRow(row, false); err == nil {
		t.Fatal("strict scan should fail on undecryptable secret")
	}
}

// 同一把密钥读写正常，SecretUnreadable 保持为空。
func TestSessionScanSameKey(t *testing.T) {
	s := NewSessionStore(nil, []byte("key-A"))
	enc, err := s.encrypt([]byte(`{"password":"x"}`))
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	for _, tolerant := range []bool{false, true} {
		rec, err := s.scanRow(&fakeRow{id: 2, enc: enc}, tolerant)
		if err != nil {
			t.Fatalf("tolerant=%v: %v", tolerant, err)
		}
		if rec.SecretUnreadable != "" {
			t.Errorf("tolerant=%v: unexpected SecretUnreadable %q", tolerant, rec.SecretUnreadable)
		}
		if string(rec.Secret) != `{"password":"x"}` {
			t.Errorf("tolerant=%v: Secret = %s", tolerant, rec.Secret)
		}
	}
}

// 缺 gcm1: 前缀或坏 base64 的密文同样只影响该条，不 panic。
func TestSessionScanMalformedSecret(t *testing.T) {
	s := NewSessionStore(nil, []byte("key-A"))
	for _, enc := range []string{"", "not-prefixed", "gcm1:!!!", "gcm1:" + base64.StdEncoding.EncodeToString([]byte("short"))} {
		if _, err := s.scanRow(&fakeRow{id: 3, enc: enc}, true); err != nil {
			t.Errorf("enc=%q: tolerant scan failed: %v", enc, err)
		}
	}
}
