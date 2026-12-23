// plan_test.go 是计划组装的纯函数单测：端口池解析、端口分配、命令行组装
// (auth 不进命令行）、回滚步骤顺序。
package tunnel

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
)

func TestParsePortRange(t *testing.T) {
	cases := []struct {
		in      string
		wantMin int
		wantMax int
		wantErr bool
	}{
		{"20000-21000", 20000, 21000, false},
		{"", 20000, 21000, false}, // 空 = 默认池
		{" 8080 - 8085 ", 8080, 8085, false},
		{"20000", 0, 0, true},   // 缺 -
		{"0-100", 0, 0, true},   // min 非法
		{"100-99", 0, 0, true},  // min>max
		{"1-70000", 0, 0, true}, // max 超界
		{"abc-def", 0, 0, true},
	}
	for _, c := range cases {
		min, max, err := ParsePortRange(c.in)
		if (err != nil) != c.wantErr {
			t.Errorf("ParsePortRange(%q) err=%v, wantErr=%v", c.in, err, c.wantErr)
			continue
		}
		if !c.wantErr && (min != c.wantMin || max != c.wantMax) {
			t.Errorf("ParsePortRange(%q) = %d-%d, want %d-%d", c.in, min, max, c.wantMin, c.wantMax)
		}
	}
}

func TestAllocatePort(t *testing.T) {
	used := map[int]bool{20000: true, 20001: true}
	closed := map[int]bool{20002: true} // 空闲但被别的进程占着
	canListen := func(p int) bool { return !closed[p] }
	p, err := AllocatePort(20000, 20010, used, canListen)
	if err != nil {
		t.Fatal(err)
	}
	if p != 20003 {
		t.Errorf("AllocatePort = %d, want 20003（跳过台账占用与绑定失败）", p)
	}
	// 全部不可用 → 明确错误
	if _, err := AllocatePort(20000, 20002, used, canListen); err == nil {
		t.Error("端口池耗尽应报错")
	}
	// nil used / nil canListen 也能工作
	p, err = AllocatePort(21000, 21001, nil, nil)
	if err != nil || p != 21000 {
		t.Errorf("AllocatePort(nil) = %d, %v", p, err)
	}
}

func testOpts() *PlanOpts {
	return &PlanOpts{
		TaskID: 7, ViaSessionID: 3, CallbackHost: "10.0.0.5",
		PortMin: 20000, PortMax: 20100, UsedPorts: map[int]bool{},
		CanListen: func(int) bool { return true },
		DataDir:   "/data/tunnels",
	}
}

func TestPlanSocksAssembly(t *testing.T) {
	p, err := PlanSocks(testOpts())
	if err != nil {
		t.Fatal(err)
	}
	if p.Kind != KindSocks || p.Adapter != AdapterChisel {
		t.Errorf("kind/adapter = %s/%s", p.Kind, p.Adapter)
	}
	if p.ListenPort < 20000 || p.ListenPort > 20100 || p.SocksPort < 20000 || p.SocksPort > 20100 {
		t.Errorf("端口越池： listen=%d socks=%d", p.ListenPort, p.SocksPort)
	}
	if p.ListenPort == p.SocksPort {
		t.Error("listen 与 socks 端口必须不同")
	}
	if p.PlatformAddr != "10.0.0.5:"+strconv.Itoa(p.ListenPort) {
		t.Errorf("PlatformAddr = %s（应为 callback host + listen port)", p.PlatformAddr)
	}
	// server 命令行组装
	joined := strings.Join(p.ServerArgs, " ")
	for _, want := range []string{"server", "--host 0.0.0.0", "-p " + strconv.Itoa(p.ListenPort), "--reverse", "--authfile"} {
		if !strings.Contains(joined, want) {
			t.Errorf("ServerArgs 缺 %q: %s", want, joined)
		}
	}
	// auth 不得出现在任何命令行（server 走 --authfile,client 走 AUTH env)
	if strings.Contains(joined, p.AuthPass) {
		t.Error("auth 泄露进 ServerArgs")
	}
	if strings.Contains(strings.Join(p.ClientArgs, " "), p.AuthPass) {
		t.Error("auth 泄露进 ClientArgs")
	}
	if len(p.AuthPass) != 32 { // 16 字节 hex
		t.Errorf("AuthPass 长度 %d, want 32(crypto/rand 16 字节 hex)", len(p.AuthPass))
	}
	// client remote 形式：反向 socks 绑平台回环
	wantRemote := "R:127.0.0.1:" + strconv.Itoa(p.SocksPort) + ":socks"
	found := false
	for _, a := range p.ClientArgs {
		if a == wantRemote {
			found = true
		}
	}
	if !found {
		t.Errorf("ClientArgs 缺 remote %q: %v", wantRemote, p.ClientArgs)
	}
	// authfile 必须是 chisel 期望的 JSON users 格式 {"user:pass": [".*"]}
	var users map[string][]string
	if err := json.Unmarshal([]byte(p.AuthfileContent()), &users); err != nil {
		t.Fatalf("AuthfileContent 不是合法 JSON: %v", err)
	}
	key := p.AuthUser + ":" + p.AuthPass
	if got, ok := users[key]; !ok || len(got) != 1 || got[0] != ".*" {
		t.Errorf("AuthfileContent users = %v, want {%q: [\".*\"]}", users, key)
	}
}

func TestPlanPortfwdAssembly(t *testing.T) {
	o := testOpts()
	o.TargetHost, o.TargetPort = "172.16.1.8", 3306
	p, err := PlanPortfwd(o)
	if err != nil {
		t.Fatal(err)
	}
	wantRemote := "R:127.0.0.1:" + strconv.Itoa(p.LocalPort) + ":172.16.1.8:3306"
	found := false
	for _, a := range p.ClientArgs {
		if a == wantRemote {
			found = true
		}
	}
	if !found {
		t.Errorf("ClientArgs 缺 remote %q: %v", wantRemote, p.ClientArgs)
	}
	// 缺 target 必须报错
	if _, err := PlanPortfwd(testOpts()); err == nil {
		t.Error("portfwd 缺 target 应报错")
	}
	// 缺 callback host 必须报错
	o2 := testOpts()
	o2.CallbackHost = ""
	if _, err := PlanSocks(o2); err == nil {
		t.Error("缺 callback host 应报错")
	}
}

func TestPlanSocksPortPoolExhausted(t *testing.T) {
	o := testOpts()
	o.PortMin, o.PortMax = 20000, 20000 // 只有一个口，socks 需要两个
	if _, err := PlanSocks(o); err == nil {
		t.Error("端口池不够分配两个口应报错")
	}
}

func TestRollbackStepsOrder(t *testing.T) {
	p, err := PlanSocks(testOpts())
	if err != nil {
		t.Fatal(err)
	}
	p.RemotePID, p.ServerPID, p.StageToken = 1234, 5678, "tok"
	steps := p.RollbackSteps()
	wantOrder := []string{"remote_process", "remote_files", "server_process", "stage_entry", "authfile", "ledger_row"}
	if len(steps) != len(wantOrder) {
		t.Fatalf("回滚步数 %d, want %d", len(steps), len(wantOrder))
	}
	for i, layer := range wantOrder {
		if steps[i].Layer != layer {
			t.Errorf("回滚第 %d 步 = %s, want %s（先目标侧后平台侧，台账最后删）", i, steps[i].Layer, layer)
		}
	}
}

// PlanSuo5 builds an INBOUND HTTP tunnel through the webshell: the platform
// connects to the target, so the target needs no egress and the plan needs no
// platform callback address. Its options deliberately have no CallbackHost
// field; this pins that so nobody "unifies" the two adapters and makes suo5
// depend on ARTEX_CALLBACK_ADDR — which is exactly the setting a no-egress lab
// cannot provide.
func TestPlanSuo5NeedsNoCallbackHost(t *testing.T) {
	p, err := PlanSuo5(&Suo5PlanOpts{
		TaskID: 7, ViaSessionID: 3,
		ShellURL:    "http://10.10.30.20/uploads/x.php",
		SessionKind: "http_php",
		VerifyAddr:  "10.10.30.20:80",
		PortMin:     20000, PortMax: 20100, UsedPorts: map[int]bool{},
		CanListen: func(int) bool { return true },
		DataDir:   "/data/tunnels",
	})
	if err != nil {
		t.Fatalf("PlanSuo5 should not need a callback address: %v", err)
	}
	if p.Adapter != AdapterSuo5 {
		t.Fatalf("adapter = %q, want %q", p.Adapter, AdapterSuo5)
	}
	if p.PlatformAddr != "" {
		t.Errorf("suo5 plan should carry no platform callback address, got %q", p.PlatformAddr)
	}
}

// payload_dir / payload_url let tunnel_deploy place the suo5 payload somewhere
// other than the session cwd when the cwd is not under the Web root (an SSTI
// dynamic-route session has no webshell file, so "same directory as the
// webshell" is meaningless and the derived URL 404s).
func TestPlanSuo5ExplicitPayloadDirAndURL(t *testing.T) {
	base := func() *Suo5PlanOpts {
		return &Suo5PlanOpts{
			TaskID: 7, ViaSessionID: 3,
			ShellURL:    "http://20.2.87.158:25001/_xs2",
			SessionKind: "http_phpcmd",
			VerifyAddr:  "20.2.87.158:25001",
			PortMin:     20000, PortMax: 20100, UsedPorts: map[int]bool{},
			CanListen: func(int) bool { return true },
			DataDir:   "/data/tunnels",
		}
	}
	// 默认：目录留空（部署时按 pwd 推导），URL 按 ShellURL 同目录推导。
	p, err := PlanSuo5(base())
	if err != nil {
		t.Fatalf("default: %v", err)
	}
	if p.PayloadDir != "" {
		t.Errorf("default PayloadDir = %q, want empty", p.PayloadDir)
	}
	if want := "http://20.2.87.158:25001/" + p.PayloadName; p.PayloadURL != want {
		t.Errorf("default PayloadURL = %q, want %q", p.PayloadURL, want)
	}

	// 显式目录 + URL：原样带上（目录去尾斜杠）。
	o := base()
	o.PayloadDir = "/app/static/uploads/"
	o.PayloadURL = "http://20.2.87.158:25001/static/uploads/x.php"
	p, err = PlanSuo5(o)
	if err != nil {
		t.Fatalf("explicit: %v", err)
	}
	if p.PayloadDir != "/app/static/uploads" {
		t.Errorf("PayloadDir = %q, want /app/static/uploads", p.PayloadDir)
	}
	if p.PayloadURL != o.PayloadURL {
		t.Errorf("PayloadURL = %q, want %q", p.PayloadURL, o.PayloadURL)
	}
	if p.ServerArgs[1] != o.PayloadURL { // Suo5Args: -t <url>
		t.Errorf("suo5 -t should target the explicit URL, got %v", p.ServerArgs)
	}

	// 非法 URL 被拒绝，而不是带着坏参数起 CLI。
	o = base()
	o.PayloadURL = "not a url"
	if _, err := PlanSuo5(o); err == nil {
		t.Fatal("invalid payload_url should be rejected")
	}
}

// parseRemoteDir guards a caller-supplied directory that gets inlined into a
// remote shell command; it must be as strict as parsePwd is on pwd output.
func TestParseRemoteDir(t *testing.T) {
	ok := []string{"/app/static", "/var/www/html/uploads/", `C:\inetpub\wwwroot`, "  /srv/x  "}
	for _, d := range ok {
		if err := parseRemoteDir(d); err != nil {
			t.Errorf("parseRemoteDir(%q) = %v, want nil", d, err)
		}
	}
	bad := []string{"", "relative/dir", "/tmp/x;rm -rf /", "/tmp/$(id)", "/tmp/`id`", "/tmp/'", `/tmp/"`}
	for _, d := range bad {
		if err := parseRemoteDir(d); err == nil {
			t.Errorf("parseRemoteDir(%q) = nil, want error", d)
		}
	}
}
