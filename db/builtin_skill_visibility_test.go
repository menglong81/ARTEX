package db

import "testing"

func TestBuiltinSkillVisibilityIncludesPortedReconSkills(t *testing.T) {
	want := []string{"api-security", "ai-app-security", "patch-diff", "codeaudit", "nuclei-scan", "bbot-recon"}
	for _, name := range want {
		agents, ok := builtinSkillVisibility[name]
		if !ok {
			t.Fatalf("%s missing from builtinSkillVisibility: agents will not see it by default", name)
		}
		seen := map[string]bool{}
		for _, a := range agents {
			seen[a] = true
		}
		for _, need := range []string{"auto", "pentest", "worker"} {
			if !seen[need] {
				t.Fatalf("%s not bound to %s: %v", name, need, agents)
			}
		}
	}
}
