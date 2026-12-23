package server

import (
	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/guard"
)

// settingRoEEnforcement is read by session and tunnel registration.
// Missing or any value other than strict/off behaves as warn (alert and allow).
const settingRoEEnforcement = "roe_enforcement"

func scopeRulesFromRows(rows []db.TaskScope) []guard.ScopeRule {
	out := make([]guard.ScopeRule, 0, len(rows))
	for _, r := range rows {
		switch r.Kind {
		case "root_domain", "subdomain":
			if r.Domain != "" {
				out = append(out, guard.ScopeRule{Kind: "domain", Value: r.Domain})
			}
		case "ip", "cidr":
			if r.Net != "" {
				out = append(out, guard.ScopeRule{Kind: "cidr", Value: r.Net})
			}
		case "icp":
			if r.Value != "" {
				out = append(out, guard.ScopeRule{Kind: "icp", Value: r.Value})
			}
		}
	}
	return out
}
