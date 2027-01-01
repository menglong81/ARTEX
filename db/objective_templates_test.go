package db

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestBuiltinObjectiveTemplatesAreComplete(t *testing.T) {
	if len(builtinObjectiveTemplates) != 8 {
		t.Fatalf("builtin templates = %d, want 8", len(builtinObjectiveTemplates))
	}
	seen := map[string]bool{}
	for _, tmpl := range builtinObjectiveTemplates {
		in, nkey, err := normalizeTaskTemplateInput(TaskTemplateInput{
			Name: tmpl.name, Description: tmpl.description, Goal: tmpl.goal,
		})
		if err != nil {
			t.Fatalf("%s: %v", tmpl.name, err)
		}
		if seen[nkey] {
			t.Fatalf("duplicate template name %q", in.Name)
		}
		seen[nkey] = true
		if !strings.Contains(in.Goal, "<目标范围>") {
			t.Fatalf("%s goal missing scope placeholder", in.Name)
		}
		if utf8.RuneCountInString(in.Goal) < 80 {
			t.Fatalf("%s goal is too short to bound a task", in.Name)
		}
		for _, banned := range []string{"立足点", "平台会话", "登记会话", "持久会话", "进入内网", "内网可达", "访问内网"} {
			if strings.Contains(in.Goal, banned) || strings.Contains(in.Description, banned) {
				t.Fatalf("%s contains foothold/tunnel phrase %q", in.Name, banned)
			}
		}
	}
}

func TestSeedObjectiveTemplatesOnceAndPreserveEdits(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v) — skipping", err)
	}
	defer d.Close()

	listed, err := d.ListTaskTemplates()
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]*TaskTemplate{}
	for _, tmpl := range listed {
		byName[tmpl.Name] = tmpl
	}
	for _, want := range builtinObjectiveTemplates {
		got := byName[want.name]
		if got == nil {
			t.Fatalf("seeded template %q missing", want.name)
		}
	}

	target := byName[builtinObjectiveTemplates[0].name]
	original := *target
	t.Cleanup(func() {
		listed, err := d.ListTaskTemplates()
		if err != nil {
			return
		}
		for _, tmpl := range listed {
			if tmpl.Name == original.Name {
				_, _ = d.PatchTaskTemplate(tmpl.ID, TaskTemplatePatch{
					Name: &original.Name, Description: &original.Description, Goal: &original.Goal,
				})
				_ = d.SetSetting(objectiveTemplatesSeedSetting, "done")
				return
			}
		}
		_, _ = d.CreateTaskTemplate(TaskTemplateInput{
			Name: original.Name, Description: original.Description, Goal: original.Goal,
		})
		_ = d.SetSetting(objectiveTemplatesSeedSetting, "done")
	})

	editedGoal := original.Goal + "\n操作员已改写。"
	if _, err := d.PatchTaskTemplate(original.ID, TaskTemplatePatch{Goal: &editedGoal}); err != nil {
		t.Fatal(err)
	}
	if err := d.SetSetting(objectiveTemplatesSeedSetting, ""); err != nil {
		t.Fatal(err)
	}
	if err := d.seedObjectiveTemplates(); err != nil {
		t.Fatal(err)
	}
	got, err := d.GetTaskTemplate(original.ID)
	if err != nil || got == nil {
		t.Fatalf("GetTaskTemplate = %+v, %v", got, err)
	}
	if got.Goal != editedGoal {
		t.Fatalf("reseed overwrote edited goal")
	}

	if _, err := d.DeleteTaskTemplate(original.ID); err != nil {
		t.Fatal(err)
	}
	if err := d.seedObjectiveTemplates(); err != nil {
		t.Fatal(err)
	}
	listed, err = d.ListTaskTemplates()
	if err != nil {
		t.Fatal(err)
	}
	for _, tmpl := range listed {
		if tmpl.Name == original.Name {
			t.Fatalf("deleted builtin template %q was resurrected", original.Name)
		}
	}

	if _, err := d.CreateTaskTemplate(TaskTemplateInput{
		Name: original.Name, Description: original.Description, Goal: original.Goal,
	}); err != nil {
		t.Fatal(err)
	}
}
