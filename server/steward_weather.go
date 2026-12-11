package main

// Weather Alerts for Steward and outside agents: read only. It reports the asker's own
// watch (the places and people they chose, within what's shared with them) and any active
// alerts, with where they come from. Changing what's watched stays in the app and the console.
// Alerts are extra help, never the way emergencies reach anyone.

const weatherNote = "Weather Alerts are extra help, not an emergency warning service: official alerts and local authorities come first."

func (s *Server) stewardWeather(me *Member, _ map[string]any) any {
	out, _ := s.callAs(me, s.handleWeatherAlerts, "GET", "/api/weather/alerts", nil, nil).(map[string]any)
	if e, ok := out["error"]; ok {
		return map[string]any{"error": flatErr(e)}
	}
	watch, _ := out["watch"].(map[string]any)
	if on, _ := watch["on"].(bool); !on {
		return map[string]any{"watching": false, "say": "Weather Alerts is off for them. They switch it on in Tools → Weather Alerts.", "note": weatherNote}
	}
	res := map[string]any{"watching": true, "provider": out["provider"], "coverage": out["coverage"], "note": weatherNote}
	for _, k := range []string{"alerts", "updated", "error"} {
		if v, ok := out[k]; ok {
			res[k] = v
		}
	}
	return res
}

func init() {
	assistantTools = append(assistantTools, assistantTool{"weather",
		"The asker's Weather Alerts: whether they watch, and any active alerts for what they watch (read only; they change it in Tools).",
		obj(map[string]any{}), (*Server).stewardWeather})
	// Part of the places skill (no line of its own in the index Steward reads every time).
	for i := range assistantSkills {
		if assistantSkills[i].Name == "places" {
			sk := &assistantSkills[i]
			sk.Rules += "\n- weather reads their Weather Alerts: say where an alert comes from and when it ends, never as a guarantee (official alerts come first). Off: say how to switch it on; don't guess the weather."
			sk.Actions = append(sk.Actions, "weather")
			sk.Words = append(sk.Words, "weather warning", "weather alert", "storm", "tornado", "flood", "hurricane", "blizzard")
		}
	}
	actionScope["weather"] = "location"
}
