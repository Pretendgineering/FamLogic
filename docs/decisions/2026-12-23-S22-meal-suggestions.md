# Meal suggestions come from the plan's own history

Status: Proposed (the profiles thread, 23 December 2026; not yet seen by Taylor)

IDEA-124 asks for suggestions from what the family has had before. Built without any outside service or AI: a meal is offered when it was planned in the last six months, ordered by how often, then by how long since it was last planned. A meal is left out for ten days around the day (adjustable per request up to 60), when it is already planned that day, and when it is a leftover. Recipes the person cannot see are not offered. It is a read only: it plans nothing.

Easy to change later: the ten-day default and the six-month window are constants in `server/internal/meals/suggest.go`.
