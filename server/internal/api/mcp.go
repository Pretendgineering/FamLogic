package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/agents"
	"github.com/pretendgineering/famlogic/server/internal/calendar"
	"github.com/pretendgineering/famlogic/server/internal/meals"
	"github.com/pretendgineering/famlogic/server/internal/pantry"
	"github.com/pretendgineering/famlogic/server/internal/recipes"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
)

// MCP (the Model Context Protocol, JSON-RPC over one HTTP POST) for agent credentials. It is a second
// way in to exactly the same operations as the HTTP routes, never a wider one: each tool names the area
// and action a credential must hold, and every call runs the same per-use check and then the same service
// call as the maker. The group is the credential's own; it never takes a group from the caller.

// MCPGroups resolves which group a credential was made for.
type MCPGroups interface {
	AgentAuth
	GroupOf(ctx context.Context, secret string) (string, bool)
}

type mcpTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	area        string
	action      string
	run         func(ctx context.Context, a records.Actor, args map[string]any) (any, error)
}

func obj(props map[string]any, required ...string) map[string]any {
	m := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		m["required"] = required
	}
	return m
}

func argString(args map[string]any, k string) string { v, _ := args[k].(string); return v }

// mcpTools are the operations a credential may use over MCP. A tool appears for a credential only when it
// was given the tool's grant. Adding a route to the HTTP side means adding its tool here, never the reverse.
func mcpTools(ts TaskService, cs CalendarService, ms MealService, rs RecipeService, ps PantryService) []mcpTool {
	tools := []mcpTool{
		{Name: "list_tasks", Description: "List the tasks, checklists, chores or routines the key's owner may see. Open ones come first.",
			InputSchema: obj(map[string]any{"tab": map[string]any{"type": "string", "enum": []string{"tasks", "checklists", "chores", "routines"}}}),
			area:        "tasks", action: "view",
			run: func(ctx context.Context, a records.Actor, args map[string]any) (any, error) {
				tab := argString(args, "tab")
				if tab == "" {
					tab = "tasks"
				}
				list, err := ts.List(ctx, a, tab)
				if err != nil {
					return nil, err
				}
				out := make([]Task, 0, len(list))
				for _, t := range list {
					out = append(out, apiTask(t, tasks.Waiting{}))
				}
				return map[string]any{"tasks": out}, nil
			}},
		{Name: "get_task", Description: "Open one task or checklist by id.",
			InputSchema: obj(map[string]any{"id": map[string]any{"type": "string"}}, "id"),
			area:        "tasks", action: "view",
			run: func(ctx context.Context, a records.Actor, args map[string]any) (any, error) {
				t, err := ts.Get(ctx, a, argString(args, "id"))
				if err != nil {
					return nil, err
				}
				w, _ := ts.Waiting(ctx, a, t)
				return apiTask(t, w), nil
			}},
		{Name: "tick_item", Description: "Tick or untick one checklist item. Needs the task's baseRevision (from get_task) and a changeId you choose; repeating the same changeId changes nothing twice.",
			InputSchema: obj(map[string]any{"id": map[string]any{"type": "string"}, "itemId": map[string]any{"type": "string"}, "done": map[string]any{"type": "boolean"},
				"baseRevision": map[string]any{"type": "integer"}, "changeId": map[string]any{"type": "string"}}, "id", "itemId", "done", "baseRevision", "changeId"),
			area: "tasks", action: "complete",
			run: func(ctx context.Context, a records.Actor, args map[string]any) (any, error) {
				done, _ := args["done"].(bool)
				t, err := ts.SetItem(ctx, a, argString(args, "id"), argInt(args, "baseRevision"), argString(args, "itemId"), done, argString(args, "changeId"))
				if err != nil {
					return nil, err
				}
				return apiTask(t, tasks.Waiting{}), nil
			}},
		{Name: "complete_task", Description: "Mark a task done. Needs baseRevision and a changeId. It cannot finish a task over unmet prerequisites; that is a person's decision.",
			InputSchema: obj(map[string]any{"id": map[string]any{"type": "string"}, "baseRevision": map[string]any{"type": "integer"}, "changeId": map[string]any{"type": "string"}}, "id", "baseRevision", "changeId"),
			area:        "tasks", action: "complete",
			run: func(ctx context.Context, a records.Actor, args map[string]any) (any, error) {
				t, err := ts.Complete(ctx, a, argString(args, "id"), argInt(args, "baseRevision"), argString(args, "changeId"))
				if err != nil {
					return nil, err
				}
				return apiTask(t, tasks.Waiting{}), nil
			}},
	}
	if cs != nil {
		tools = append(tools, calendarTools(cs)...)
	}
	if ms != nil {
		tools = append(tools, mealTools(ms)...)
	}
	if rs != nil {
		tools = append(tools, recipeTools(rs)...)
	}
	if ps != nil {
		tools = append(tools, pantryTools(ps)...)
	}
	return tools
}

// calendarTools are the reads a credential holding calendar Read may make: the same service calls as the HTTP routes.
func calendarTools(cs CalendarService) []mcpTool {
	return []mcpTool{
		{Name: "list_calendars", Description: "List the calendars the key's owner may see.",
			InputSchema: obj(map[string]any{}),
			area:        "calendar", action: "view",
			run: func(ctx context.Context, a records.Actor, args map[string]any) (any, error) {
				list, err := cs.ListCalendars(ctx, a)
				if err != nil {
					return nil, err
				}
				out := make([]Calendar, 0, len(list))
				for _, c := range list {
					out = append(out, apiCalendar(c))
				}
				return map[string]any{"calendars": out}, nil
			}},
		{Name: "list_events", Description: "List what is on the calendar between two times, with repeating events spread out. from and to look like 2026-12-25T00:00:00Z.",
			InputSchema: obj(map[string]any{"from": map[string]any{"type": "string"}, "to": map[string]any{"type": "string"}}, "from", "to"),
			area:        "calendar", action: "view",
			run: func(ctx context.Context, a records.Actor, args map[string]any) (any, error) {
				from, err1 := time.Parse(time.RFC3339, argString(args, "from"))
				to, err2 := time.Parse(time.RFC3339, argString(args, "to"))
				if err1 != nil || err2 != nil {
					return nil, fmt.Errorf("%w: from and to must look like 2026-12-25T00:00:00Z", records.ErrBadInput)
				}
				if to.Sub(from) > 400*24*time.Hour {
					return nil, fmt.Errorf("%w: ask for at most 400 days at a time", records.ErrBadInput)
				}
				list, err := cs.Occurrences(ctx, a, from, to)
				if err != nil {
					return nil, err
				}
				out := make([]CalendarOccurrence, 0, len(list))
				for _, i := range list {
					out = append(out, CalendarOccurrence{EventId: i.EventID, CalendarId: i.CalendarID, OccurrenceKey: i.OccurrenceKey, Title: i.Title, Notes: i.Notes,
						Location: i.Location, Zone: i.Zone, Start: i.Start, End: i.End, AllDay: i.AllDay, Recurring: i.Recurring, Moved: i.Moved})
				}
				return map[string]any{"occurrences": out}, nil
			}},
	}
}

func mealTools(ms MealService) []mcpTool {
	return []mcpTool{
		{Name: "list_meals", Description: "List the planned meals for some days, starting at a day (default today, 7 days, at most 60). from looks like 2026-12-25.",
			InputSchema: obj(map[string]any{"from": map[string]any{"type": "string"}, "days": map[string]any{"type": "integer"}}),
			area:        "meals", action: "view",
			run: func(ctx context.Context, a records.Actor, args map[string]any) (any, error) {
				from, days := argString(args, "from"), argInt(args, "days")
				if from == "" {
					from = time.Now().Format("2006-01-02")
				} else if _, err := time.Parse("2006-01-02", from); err != nil {
					return nil, fmt.Errorf("%w: from must look like 2026-12-25", records.ErrBadInput)
				}
				if days <= 0 {
					days = 7
				}
				if days > 60 {
					return nil, fmt.Errorf("%w: ask for at most 60 days at a time", records.ErrBadInput)
				}
				list, err := ms.Week(ctx, a, from, days)
				if err != nil {
					return nil, err
				}
				out := make([]Meal, 0, len(list))
				for _, e := range list {
					out = append(out, apiMeal(e))
				}
				return map[string]any{"meals": out}, nil
			}},
	}
}

func recipeTools(rs RecipeService) []mcpTool {
	return []mcpTool{
		{Name: "list_recipes", Description: "List the recipes the key's owner may see, with their ingredients and steps.",
			InputSchema: obj(map[string]any{}),
			area:        "recipes", action: "view",
			run: func(ctx context.Context, a records.Actor, args map[string]any) (any, error) {
				list, err := rs.List(ctx, a)
				if err != nil {
					return nil, err
				}
				out := make([]Recipe, 0, len(list))
				for _, x := range list {
					out = append(out, apiRecipe(x))
				}
				return map[string]any{"recipes": out}, nil
			}},
	}
}

func pantryTools(ps PantryService) []mcpTool {
	return []mcpTool{
		{Name: "list_pantry", Description: "List what is in the pantry, with how much of each.",
			InputSchema: obj(map[string]any{}),
			area:        "pantry", action: "view",
			run: func(ctx context.Context, a records.Actor, args map[string]any) (any, error) {
				items, err := ps.Items(ctx, a)
				if err != nil {
					return nil, err
				}
				out := make([]PantryItem, 0, len(items))
				for _, i := range items {
					out = append(out, apiPantryItem(i))
				}
				return map[string]any{"items": out}, nil
			}},
	}
}

func argInt(args map[string]any, k string) int { v, _ := args[k].(float64); return int(v) }

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

func rpcError(w http.ResponseWriter, id json.RawMessage, code int, msg string) {
	writeJSON(w, http.StatusOK, map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": code, "message": msg}})
}

func rpcResult(w http.ResponseWriter, id json.RawMessage, result any) {
	writeJSON(w, http.StatusOK, map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
}

func mcpRoutes(mux *http.ServeMux, gs Groups, ag MCPGroups, ts TaskService, cs CalendarService, ms MealService, rs RecipeService, ps PantryService) {
	tools := mcpTools(ts, cs, ms, rs, ps)
	mux.HandleFunc("POST /v1/mcp", func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		token = strings.TrimSpace(token)
		if !ok || !strings.HasPrefix(token, agents.SecretPrefix) {
			writeError(w, http.StatusUnauthorized, "not signed in")
			return
		}
		group, known := ag.GroupOf(r.Context(), token)
		if !known {
			writeError(w, http.StatusUnauthorized, "not signed in")
			return
		}
		var req rpcRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil || req.JSONRPC != "2.0" {
			rpcError(w, nil, -32700, "send one JSON-RPC 2.0 message")
			return
		}
		if len(req.ID) == 0 { // a notification: nothing to answer
			w.WriteHeader(http.StatusAccepted)
			return
		}
		// held is what this credential is allowed to use right now.
		held := func(t mcpTool) (agents.Decision, bool, error) {
			d, err := ag.Authorize(r.Context(), token, group, t.area, t.action)
			return d, d.Allowed, err
		}
		switch req.Method {
		case "initialize":
			rpcResult(w, req.ID, map[string]any{"protocolVersion": "2025-03-26", "capabilities": map[string]any{"tools": map[string]any{}},
				"serverInfo": map[string]any{"name": "famlogic", "version": "1"}})
		case "ping":
			rpcResult(w, req.ID, map[string]any{})
		case "tools/list":
			list := []mcpTool{}
			var first agents.Decision
			for _, t := range tools {
				d, ok, err := held(t)
				if err != nil {
					rpcError(w, req.ID, -32603, "something went wrong")
					return
				}
				if !ok && d.Reason != agents.DenyScope && d.Reason != agents.DenyMaker {
					writeError(w, http.StatusUnauthorized, "not signed in") // revoked, paused, expired
					return
				}
				if ok {
					first = d
					list = append(list, t)
				}
			}
			if first.CredentialID != "" {
				_ = ag.Touch(r.Context(), first.CredentialID)
			}
			rpcResult(w, req.ID, map[string]any{"tools": list})
		case "tools/call":
			var p struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			}
			if err := json.Unmarshal(req.Params, &p); err != nil {
				rpcError(w, req.ID, -32602, "send a tool name and its arguments")
				return
			}
			for _, t := range tools {
				if t.Name != p.Name {
					continue
				}
				d, ok, err := held(t)
				if err != nil {
					rpcError(w, req.ID, -32603, "something went wrong")
					return
				}
				if !ok {
					switch d.Reason {
					case agents.DenyScope, agents.DenyMaker, agents.DenyGroup:
						rpcResult(w, req.ID, map[string]any{"isError": true, "content": []map[string]any{{"type": "text", "text": "you cannot do that here"}}})
					default:
						writeError(w, http.StatusUnauthorized, "not signed in")
					}
					return
				}
				_ = ag.Touch(r.Context(), d.CredentialID)
				a, ok2 := resolveAgentActor(r, gs, d)
				if !ok2 {
					rpcResult(w, req.ID, map[string]any{"isError": true, "content": []map[string]any{{"type": "text", "text": "you cannot do that here"}}})
					return
				}
				ctx := records.WithVia(r.Context(), "AI and API access: "+d.Name)
				out, err := t.run(ctx, a, p.Arguments)
				if err != nil {
					rpcResult(w, req.ID, map[string]any{"isError": true, "content": []map[string]any{{"type": "text", "text": mcpFailure(err)}}})
					return
				}
				b, _ := json.Marshal(out)
				rpcResult(w, req.ID, map[string]any{"content": []map[string]any{{"type": "text", "text": string(b)}}})
				return
			}
			rpcError(w, req.ID, -32602, "no such tool")
		default:
			rpcError(w, req.ID, -32601, "method not supported")
		}
	})
}

// mcpFailure is the plain sentence a tool error gives the agent; it never carries internal detail.
func mcpFailure(err error) string {
	var cf *records.ConflictError
	switch {
	case errors.As(err, &cf):
		return "it changed since you read it; get it again and retry"
	case isErr(err, tasks.ErrBlocked):
		return "this task is waiting on others"
	case isErr(err, tasks.ErrNotFound):
		return "no such task"
	case isErr(err, tasks.ErrNotAllowed):
		return "you cannot do that here"
	case isErr(err, tasks.ErrBad), isErr(err, records.ErrBadInput):
		return err.Error()
	case isErr(err, calendar.ErrNotAllowed), isErr(err, meals.ErrNotAllowed), isErr(err, recipes.ErrNotAllowed), isErr(err, pantry.ErrNotAllowed):
		return "you cannot do that here"
	default:
		return "something went wrong"
	}
}

func isErr(err, target error) bool { return errors.Is(err, target) }

// resolveAgentActor is the maker acting in the credential's group, unless the group is suspended or going.
func resolveAgentActor(r *http.Request, gs Groups, d agents.Decision) (records.Actor, bool) {
	sum, err := gs.Switch(r.Context(), d.AccountID, d.GroupID)
	if err != nil || sum.Suspended || sum.DeletionState != "" {
		return records.Actor{}, false
	}
	return records.Actor{AccountID: d.AccountID, GroupID: sum.GroupID}, true
}
