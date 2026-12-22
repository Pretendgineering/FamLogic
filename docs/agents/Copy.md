# Words people read: empty, error and loading lines

The same on web and Android. Taken from the master specification (component states, and "say it short: one plain line for descriptions, hints and empty states"). Written down once on 22 December 2026 after a read of both clients, which already agreed on most of it.

**Empty state.** One plain line that says what belongs here: `No recipes yet. Save the ones the family cooks again and again.` Add how to add something only when this person may add it (`A grown-up can add some.` for someone who may not). Never an apology, a joke or an exclamation mark. `Nothing to do right now.` for a list that is empty because everything is done.

**Error.** `Could not <verb> <the thing>.`: `Could not save this task.`, `Could not load chores.`. When the server sent its own words, show those instead. `Something went wrong.` only when nothing more is known. No `Oops`, `Sorry`, `Unfortunately` or `Please`.

**No connection.** The card title is `Cannot reach the server`. The line is `Cannot reach the server. Check the connection and try again.` A screen that keeps working says what it kept: `Cannot reach the server. Showing the last settings.` The bare `Cannot reach the server.` is not used.

**Loading.** A stable skeleton, not zeros and not the words "Loading...".

**Always.** No emoji in interface text (they are people's own icons and nudges). Plain words. Present features as they are now.

## What checks this

`web/src/ui/copy.test.ts` reads the web source and the Android source and fails on an apology word, an exclamation mark, an emoji, a bare `Cannot reach the server.`, and a contraction at the start of a failure line. `web/src/shell/features.android.test.ts` keeps the Groups list the same on both. Everything else in this file is a convention for the person writing the screen; when two screens show the same thing, copy the other client's wording.
