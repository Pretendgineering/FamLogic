-- Food swaps on one meal (S22): a meal can record "use Y instead of X" for one ingredient of its
-- recipe. It changes that meal's shopping lines only, never the recipe, and never clears a dietary
-- warning. Kept as a small JSON list on the meal. Proposed.
ALTER TABLE meal_entries ADD COLUMN swaps TEXT NOT NULL DEFAULT '[]';
