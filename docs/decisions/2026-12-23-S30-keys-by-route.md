# Keys work route by route, and the module list is a table not a rule

Status: Proposed (the profiles thread, 23 December 2026; direction from Taylor's message that an AI tool gets what the person has, narrowed by per-module controls)

A credential is accepted only on routes that opt in, starting with reading tasks, so nothing new is reachable by accident and every route is reviewed before a key can use it. Writes are opted in one route at a time. The list of modules a key can be given (tasks, shopping, calendar, pantry, recipes, meals) and its actions (read, tick off, add, change what it added, change anything shared) is a plain table, not a rule in the spec: Vault, Health, Budget, location, profiles and delete can be added later as switches that are off by default with a warning shown on the sensitive ones, each with its own per-route check. The earlier choice to leave those out was made while building, not by the master spec.

Easy to change later: add a module in `server/internal/agents/agents.go` (`scopes`) and opt its routes in with `agentOr` in `server/internal/api/agentauth.go`.
