# Leftovers and recipe comparison on the meal dialog

Status: Proposed (the profiles thread, 23 December 2026; not yet seen by Taylor)

A meal's dialog offers "Plan the leftovers": a day (default the next day) and a meal (default Lunch when the group has one). The leftover is its own meal named "Leftover <meal>", points at the first, adds no ingredients and says nothing about who ate the first dinner. "See what changed" appears only when the recipe has a newer version and lists servings, ingredients (added, removed, re-measured) and reworded steps in plain words; it changes nothing until the person chooses the existing "Use the newest recipe version".

Easy to change later: both live in `web/src/meals/Meals.svelte` and `compare.ts`; no server rule depends on them.
