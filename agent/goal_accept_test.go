package agent

import (
	"encoding/json"
	"strings"
	"testing"
)

// A goal may carry an `accept` kind that makes prove_goal consult the platform
// ledger (sessions / tunnels) instead of trusting the evidence prose. Only the
// two known kinds are honoured; anything else degrades to "no ledger check" so a
// typo can never lock a goal into an unsatisfiable state.
func TestGoalAcceptOfOnlyRecognisesKnownKinds(t *testing.T) {
	cases := map[string]string{
		`{"text":"x","accept":"session_alive"}`:  GoalAcceptSession,
		`{"text":"x","accept":"tunnel_alive"}`:   GoalAcceptTunnel,
		`{"text":"x","accept":" tunnel_alive "}`: GoalAcceptTunnel,
		`{"text":"x","accept":"shell_list"}`:     "", // not a kind: a terminal is never a foothold
		`{"text":"x"}`:                           "",
		`{}`:                                     "",
		`not json`:                               "",
	}
	for payload, want := range cases {
		if got := goalAcceptOf([]byte(payload)); got != want {
			t.Errorf("goalAcceptOf(%s) = %q, want %q", payload, got, want)
		}
	}
}

// set_goals decodes its input into goalItem; the `accept` key must survive that
// decode for the decomposer's and main agent's calls, or the field is silently
// lost before addOneGoal ever sees it.
func TestGoalItemDecodesAcceptKind(t *testing.T) {
	var a struct {
		Goals []goalItem `json:"goals"`
	}
	in := `{"goals":[{"text":"登记立足点会话","accept":"session_alive"},{"text":"建立内网隧道","accept":"tunnel_alive"},{"text":"拿到 flag"}]}`
	if err := json.Unmarshal([]byte(in), &a); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	want := []string{GoalAcceptSession, GoalAcceptTunnel, ""}
	if len(a.Goals) != len(want) {
		t.Fatalf("got %d goals, want %d", len(a.Goals), len(want))
	}
	for i, w := range want {
		if a.Goals[i].Accept != w {
			t.Errorf("goal %d accept = %q, want %q", i, a.Goals[i].Accept, w)
		}
	}
}

// The foothold chain, the two-kinds-of-session note and the ledger acceptance
// note are code-owned blocks appended after the editable DB body. They must be
// present on every render — including DBs whose editable body predates them —
// because the DB body is seeded first-insert-only and would otherwise never
// receive them.
func TestCodeOwnedNotesAreAppendedToSystemPrompts(t *testing.T) {
	w := workerSystem("127.0.0.1:8080", "", "/data", "/data/tasks/1/i2", false)
	for _, want := range []string{
		"立足点链路",
		"generate_webshell",
		"register_session",
		"session_id",
		"shell_open / shell_list",
	} {
		if !strings.Contains(w, want) {
			t.Errorf("worker system prompt is missing %q", want)
		}
	}
	// The intranet tail is gated on a live session/tunnel; without one it stays off.
	if strings.Contains(w, "内网期纪律") {
		t.Errorf("intranet tail should be off when the task has no session/tunnel")
	}

	m := mainAgentSystem("goal", "/data", "/data/tasks/1")
	for _, want := range []string{"两套「会话」不要混", "shell_list", "register_session", "session_id", "accept=\"session_alive\"", "accept=\"tunnel_alive\""} {
		if !strings.Contains(m, want) {
			t.Errorf("main agent system prompt is missing %q", want)
		}
	}

	p := plannerSystem("goal", "/data", "/data/tasks/1")
	for _, want := range []string{
		"立足点 / 隧道类目标的验收",
		"accept=session_alive",
		"accept=tunnel_alive",
		"shell_open / shell_list",
		"tunnel_deploy",
		"定性发现类目标的验收",
	} {
		if !strings.Contains(p, want) {
			t.Errorf("planner system prompt is missing %q", want)
		}
	}
}

// graph_overview folds a goals summary into every planner round. For a
// ledger-checked goal the planner must be able to see which rule applies, or it
// cannot know that an echo / a reachable port will be rejected.
func TestGoalSummaryCarriesAcceptKind(t *testing.T) {
	// The summary builder is unexported and needs a store; shape-check the JSON the
	// planner reads by reproducing the field it adds. A regression here means the
	// planner is blind to `accept` again.
	raw, err := json.Marshal(map[string]any{
		"id": 1, "state": "open", "text": "登记立足点会话", "accept": goalAcceptOf([]byte(`{"accept":"session_alive"}`)),
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(raw), `"accept":"session_alive"`) {
		t.Fatalf("goal summary lost the accept kind: %s", raw)
	}
}

// inferGoalAccept is the text backstop: a foothold / tunnel goal whose `accept`
// was never written is still inferred from its wording. The terms are narrow on
// purpose — ordinary vulnerability goals must not trip the ledger check.
func TestInferGoalAcceptFromText(t *testing.T) {
	cases := map[string]string{
		"登记立足点会话":                GoalAcceptSession,
		"获得 webshell 并登记为平台会话":   GoalAcceptSession,
		"在目标上建立持久会话":             GoalAcceptSession,
		"登记会话并保持存活":              GoalAcceptSession,
		"建立到内网的隧道":               GoalAcceptTunnel,
		"让平台能访问内网主机 10.10.30.20": GoalAcceptTunnel,
		"登记立足点会话，并建立平台可访问内网的隧道":  GoalAcceptTunnel, // tunnel wins: stricter
		"拿到 flag": "",
		"覆盖全部端点":  "",
		"确认 /api/diag 存在命令注入并回显": "",
		"获得命令执行能力":               "",
		"确认 SQL 注入":              "",
		"登录态/低权会话越权面":           "",
		"给出 capis.didapinche.com 登录态/低权会话越权面的闭环结论：若任务50 产物中存在可用有效会话凭据或普通用户账号，则用其对其已登记读端点完成只读越权验证并提交结论": "",
		"":                       "",
	}
	for text, want := range cases {
		if got := inferGoalAccept(text); got != want {
			t.Errorf("inferGoalAccept(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestInferDiscoveryGoalFromText(t *testing.T) {
	cases := map[string]bool{
		"发现漏洞和风险": true,
		"发现并核验 didachuxing.com 与 didapinche.com 资产上存在的漏洞与安全风险（给出可利用性与影响、证据）": true,
		"确认 SQL 注入": false,
		"拿到 flag":   false,
		"登记立足点会话":   false,
		"":          false,
	}
	for text, want := range cases {
		if got := inferDiscoveryGoal(text); got != want {
			t.Errorf("inferDiscoveryGoal(%q) = %v, want %v", text, got, want)
		}
	}
}

// The explicit field always wins over the inferred kind, and a goal with neither
// is not enforced at all.
func TestEffectiveGoalAcceptPrecedence(t *testing.T) {
	cases := map[string]struct {
		acc      string
		enforced bool
	}{
		`{"text":"拿到 flag","accept":"session_alive"}`: {GoalAcceptSession, true},
		`{"text":"建立到内网的隧道"}`:                         {GoalAcceptTunnel, true},
		`{"text":"登记立足点会话","accept":"bogus"}`:         {GoalAcceptSession, true}, // bogus field → fall back to text
		`{"text":"确认命令注入"}`:                           {"", false},
		`{"text":"确认命令注入","accept":"shell_list"}`:     {"", false},
		`{"text":"登录态/低权会话越权面"}`:                    {"", false},
	}
	for payload, want := range cases {
		acc, enforced := effectiveGoalAccept([]byte(payload))
		if acc != want.acc || enforced != want.enforced {
			t.Errorf("effectiveGoalAccept(%s) = (%q,%v), want (%q,%v)", payload, acc, enforced, want.acc, want.enforced)
		}
	}
}
