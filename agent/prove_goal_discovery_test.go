package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/Autumn-27/artex/db"
)

func callProveGoal(t *testing.T, ts *ToolSet, goalID, evidenceID int64, reason string) string {
	t.Helper()
	raw, _ := json.Marshal(map[string]any{
		"goal_id":     goalID,
		"evidence_id": evidenceID,
		"reason":      reason,
	})
	res, err := ts.proveGoal().Call(context.Background(), raw, nil)
	if err != nil {
		t.Fatalf("prove_goal call: %v", err)
	}
	return res.Flatten()
}

func TestProveGoalRejectsDiscoveryGoalWhileIntentActive(t *testing.T) {
	d := testDB(t)
	task, err := d.CreateTask("discovery gate", "发现漏洞和风险", nil, 0, 0)
	if err != nil {
		d.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = d.DeleteTask(task.ID)
		d.Close()
	})

	store := d.Exploration(task.ExplorationID)
	goalID, err := store.AddGoal(map[string]any{
		"text": "发现并核验 example.com 资产上存在的漏洞与安全风险（给出可利用性与影响、证据）",
	}, "goals")
	if err != nil {
		t.Fatal(err)
	}
	findingID, err := store.AddNode(db.KindFinding, map[string]any{
		"name": "hardcoded key", "summary": "confirmed finding", "severity": "medium",
	}, 5, "confirmed", "work#1", nil)
	if err != nil {
		t.Fatal(err)
	}
	intentID, err := store.AddIntent(map[string]any{"summary": "continue testing remaining surface"}, 5, nil, "planner")
	if err != nil {
		t.Fatal(err)
	}
	claimed, err := store.ClaimIntent(intentID, "work#1")
	if err != nil || !claimed {
		t.Fatalf("claim intent: claimed=%v err=%v", claimed, err)
	}

	tools := NewToolSet(store, "planner")
	tools.SetTaskID(task.ID)
	out := callProveGoal(t, tools, goalID, findingID, "two findings exist")

	goal, err := store.GetNode(goalID)
	if err != nil {
		t.Fatal(err)
	}
	if goal.State != "open" {
		t.Fatalf("discovery goal marked %s while intent %d is still running; prove_goal output: %s", goal.State, intentID, out)
	}
	if tools.GoalMet {
		t.Fatalf("task completed while intent %d is still running; prove_goal output: %s", intentID, out)
	}
}

func TestProveGoalAllowsDiscoveryGoalWhenNoIntentActive(t *testing.T) {
	d := testDB(t)
	task, err := d.CreateTask("discovery complete", "发现漏洞和风险", nil, 0, 0)
	if err != nil {
		d.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = d.DeleteTask(task.ID)
		d.Close()
	})

	store := d.Exploration(task.ExplorationID)
	goalID, err := store.AddGoal(map[string]any{
		"text": "发现并核验 example.com 资产上存在的漏洞与安全风险",
	}, "goals")
	if err != nil {
		t.Fatal(err)
	}
	findingID, err := store.AddNode(db.KindFinding, map[string]any{
		"name": "info leak", "summary": "confirmed finding", "severity": "low",
	}, 5, "confirmed", "work#1", nil)
	if err != nil {
		t.Fatal(err)
	}

	tools := NewToolSet(store, "planner")
	tools.SetTaskID(task.ID)
	out := callProveGoal(t, tools, goalID, findingID, "exploration finished with confirmed findings")

	goal, err := store.GetNode(goalID)
	if err != nil {
		t.Fatal(err)
	}
	if goal.State != "met" {
		t.Fatalf("discovery goal stayed %s after intents drained; prove_goal output: %s", goal.State, out)
	}
	if !tools.GoalMet {
		t.Fatalf("last discovery goal did not complete the task; prove_goal output: %s", out)
	}
}

func TestProveGoalAllowsSpecificGoalWhileIntentActive(t *testing.T) {
	d := testDB(t)
	task, err := d.CreateTask("specific goal", "确认 SQL 注入", nil, 0, 0)
	if err != nil {
		d.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = d.DeleteTask(task.ID)
		d.Close()
	})

	store := d.Exploration(task.ExplorationID)
	goalID, err := store.AddGoal(map[string]any{"text": "确认 SQL 注入"}, "goals")
	if err != nil {
		t.Fatal(err)
	}
	findingID, err := store.AddNode(db.KindFinding, map[string]any{
		"name": "sqli", "summary": "injectable", "severity": "high",
	}, 5, "confirmed", "work#1", nil)
	if err != nil {
		t.Fatal(err)
	}
	intentID, err := store.AddIntent(map[string]any{"summary": fmt.Sprintf("other work %d", time.Now().UnixNano())}, 5, nil, "planner")
	if err != nil {
		t.Fatal(err)
	}
	claimed, err := store.ClaimIntent(intentID, "work#2")
	if err != nil || !claimed {
		t.Fatalf("claim intent: claimed=%v err=%v", claimed, err)
	}

	tools := NewToolSet(store, "planner")
	tools.SetTaskID(task.ID)
	out := callProveGoal(t, tools, goalID, findingID, "sqli confirmed")

	goal, err := store.GetNode(goalID)
	if err != nil {
		t.Fatal(err)
	}
	if goal.State != "met" {
		t.Fatalf("specific goal stayed %s; prove_goal output: %s", goal.State, out)
	}
}
