package agent

import (
	"fmt"
	"strings"
	"testing"
)

func TestSkillIndexBlock_ListsNamesAndRule(t *testing.T) {
	block := SkillIndexBlock([]string{"web-authz-testing", "api-recon", "pentest-injection-classes"})
	for _, want := range []string{"api-recon", "pentest-injection-classes", "web-authz-testing"} {
		if !strings.Contains(block, want) {
			t.Fatalf("index misses %q:\n%s", want, block)
		}
	}
	// The names alone are not the point: the rule is what makes the agent open one.
	if !strings.Contains(block, "Skill 工具") || !strings.Contains(block, `"<skill>"`) {
		t.Fatalf("index misses the invoke rule:\n%s", block)
	}
	if strings.Index(block, "api-recon") > strings.Index(block, "web-authz-testing") {
		t.Fatalf("names are not sorted:\n%s", block)
	}
}

func TestSkillIndexBlock_Empty(t *testing.T) {
	if got := SkillIndexBlock(nil); got != "" {
		t.Fatalf("no skills must render nothing, got %q", got)
	}
	// An agent without skills keeps its previous prompt byte-for-byte.
	sys, boundary := deferredSystem("SYS", DeferredInfo{})
	if len(sys) != 1 || sys[0] != "SYS" || boundary != 0 {
		t.Fatalf("expected [SYS],0 — got %v,%d", sys, boundary)
	}
}

func TestSkillIndexBlock_Caps(t *testing.T) {
	var names []string
	for i := range 200 {
		names = append(names, fmt.Sprintf("skill-with-a-long-name-%03d", i))
	}
	block := SkillIndexBlock(names)
	if !strings.Contains(block, "more, all listed in the Skill tool") {
		t.Fatalf("cap must announce the hidden names:\n%s", block)
	}
	if got := len(block); got > skillIndexMax+400 {
		t.Fatalf("block not bounded: %d bytes", got)
	}
	// The cap must cut on a name boundary, never mid-name.
	lines := strings.Split(strings.TrimSpace(block), "\n")
	if len(lines) != 2 {
		t.Fatalf("index must be rule + one names line, got %d lines:\n%s", len(lines), block)
	}
	for _, part := range strings.Split(strings.Split(lines[1], " (+")[0], ", ") {
		if !strings.HasPrefix(part, "skill-with-a-long-name-") {
			t.Fatalf("cut mid-name: %q", part)
		}
	}
}

func TestDeferredSystem_IncludesSkillIndex(t *testing.T) {
	def := DeferredInfo{SkillIndex: SkillIndexBlock([]string{"api-recon"})}
	sys, _ := deferredSystem("SYS", def)
	if !strings.Contains(sys[0], "api-recon") {
		t.Fatalf("skill index must reach the system prompt:\n%s", sys[0])
	}
	if !strings.Contains(sys[0], "Skill 工具") {
		t.Fatalf("invoke rule must reach the system prompt:\n%s", sys[0])
	}
}

func TestDeferredSystem_SkillIndexKeepsGlobalBlock(t *testing.T) {
	def := DeferredInfo{
		FindingGuidance: "\n\nGUIDANCE",
		SkillIndex:      SkillIndexBlock([]string{"api-recon", "web-authz-testing"}),
		GlobalNames:     []string{"mcp__browser__navigate"},
	}
	sys, boundary := deferredSystem("SYS", def)
	if len(sys) != 2 {
		t.Fatalf("expected [SYS+guidance+index, block], got %v", sys)
	}
	if !strings.Contains(sys[0], "GUIDANCE") || !strings.Contains(sys[0], "api-recon") {
		t.Fatalf("guidance and index must stay in the first segment:\n%s", sys[0])
	}
	if strings.Index(sys[0], "GUIDANCE") > strings.Index(sys[0], "api-recon") {
		t.Fatalf("skill index must follow finding guidance:\n%s", sys[0])
	}
	if !strings.Contains(sys[1], "mcp__browser__navigate") {
		t.Fatalf("global MCP block missing:\n%s", sys[1])
	}
	if boundary != len(sys) {
		t.Fatalf("boundary=%d want %d", boundary, len(sys))
	}
}
