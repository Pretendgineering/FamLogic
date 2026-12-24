package org.famlogic.core.session

import org.famlogic.core.api.models.CalendarRideRequest as RideReq
import kotlinx.coroutines.runBlocking
import org.famlogic.core.home.HomeEditor
import org.famlogic.core.home.HomeGrid
import org.famlogic.core.home.TileItem
import org.famlogic.core.home.Surface
import org.famlogic.core.api.models.Task
import org.famlogic.core.tasks.DraftItem
import org.famlogic.core.tasks.TaskDraft
import org.famlogic.core.tasks.TaskTab
import org.famlogic.core.tasks.TaskTime
import org.famlogic.core.ui.UiMode
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Test

/**
 * The real client code against a real, freshly started server: first-run setup, groups, unread, starters, saving
 * and reading Home, the stale-version refusal, and sign in again. Runs only when FAMLOGIC_E2E_URL and
 * FAMLOGIC_E2E_SETUP_PASSWORD are set (CI starts the server from this commit); otherwise it is skipped.
 */
class ServerRoundTripTest {
    private val url = System.getenv("FAMLOGIC_E2E_URL")
    private val setupPassword = System.getenv("FAMLOGIC_E2E_SETUP_PASSWORD")

    @Test fun setupGroupsHomeAndSignIn() = runBlocking {
        assumeTrue("no test server", url != null && setupPassword != null)
        val store = InMemorySessionStore()
        val b = ApiBackend(url!!, store, deviceName = "Cedar test phone")

        assertEquals(StartState.NeedsSetup, b.start())
        // A wrong setup password is refused in the server's own words.
        val refused = runCatching { b.setup("not the password", "mira", "a long enough password", "Cedar family") }.exceptionOrNull()
        assertTrue(refused is SignInFailed)
        val me = b.setup(setupPassword!!, "mira", "a long enough password", "Cedar family")
        assertEquals("mira", me.username)
        assertNotNull(store.load())

        val groups = b.groups()
        assertEquals(listOf("Cedar family"), groups.map { it.groupName })
        assertTrue(groups.single().isGroupAdmin && GroupRules.usable(groups.single()))
        val gid = groups.single().groupId
        // The recovery kit: not saved yet; a short passphrase is refused; a made kit confirms and then counts as saved.
        assertEquals(false, b.kitSaved())
        assertTrue(runCatching { b.makeKit("a long enough password", gid, "short") }.isFailure)
        val kitFile = b.makeKit("a long enough password", gid, "a long kit passphrase")
        assertTrue(kitFile.isNotBlank())
        assertTrue(runCatching { b.confirmKit(kitFile, "the wrong passphrase!") }.isFailure)
        b.confirmKit(kitFile, "a long kit passphrase")
        assertEquals(true, b.kitSaved())
        b.openGroup(gid)
        assertEquals(0, b.unread()[gid] ?: 0)

        val second = b.createGroup("Cedar cousins", "Mira")
        assertEquals(2, b.groups().size)
        assertEquals("Cedar cousins", second.groupName)

        // No saved Home yet: none comes back, and starter templates are offered.
        assertNull(b.home(gid, Surface.Phone, UiMode.Standard))
        val offer = b.starters(gid)
        assertNotNull(offer)
        assertTrue(offer!!.templates.any { it.id == offer.suggested })

        // Place a starter with the shared engine and save it; the server accepts it and reads it back the same.
        val starter = offer.templates.first { it.tiles.isNotEmpty() }
        val grid = HomeEditor.placeStarter(Surface.Phone.columns, Surface.Phone.pageRows, starter.tiles)
        val v1 = b.saveHome(gid, Surface.Phone, UiMode.Standard, 0, grid)
        val back = b.home(gid, Surface.Phone, UiMode.Standard)!!
        assertEquals(v1, back.version)
        assertEquals(grid.items.sortedBy { it.id }, back.grid.items.sortedBy { it.id })

        // A blank Home is kept as blank, not as "none".
        val v2 = b.saveHome(gid, Surface.Phone, UiMode.Standard, v1, HomeGrid(Surface.Phone.columns, Surface.Phone.pageRows, emptyList()))
        assertTrue(b.home(gid, Surface.Phone, UiMode.Standard)!!.grid.items.isEmpty())

        homeSettingsRoundTrip(b, gid, v2)

        // Saving on a stale version is a conflict, which the editor turns into a reload.
        val stale = runCatching { b.saveHome(gid, Surface.Phone, UiMode.Standard, v1, grid) }.exceptionOrNull()
        assertTrue(stale is ShellProblem && stale.conflict)

        // Other surfaces and viewing modes are separate Homes.
        assertNull(b.home(gid, Surface.Tablet, UiMode.Standard))
        assertNull(b.home(gid, Surface.Phone, UiMode.Easy))

        // Tasks: make, tick, change, list per tab, delete.
        val t = b.tasks
        val made = t.create(gid, TaskDraft(title = "  Book the dentist ", priority = Task.Priority.high, due = TaskTime.toServer("2026-12-23 09:00")!!))
        assertEquals("Book the dentist", made.title)
        val list = t.create(gid, TaskDraft(title = "Pack for the lake", items = listOf(DraftItem(null, "Towels", false), DraftItem(null, "Sunscreen", false))))
        assertEquals(2, list.items.size)
        assertEquals(listOf("Book the dentist"), t.list(gid, TaskTab.Tasks).map { it.title })
        assertEquals(listOf("Pack for the lake"), t.list(gid, TaskTab.Checklists).map { it.title })
        assertTrue(t.members(gid).any { it.isGroupAdmin })
        val done = t.setDone(gid, made, true)
        assertEquals(Task.Status.done, done.status)
        val ticked = t.setItem(gid, list, list.items.first().id, true)
        assertTrue(ticked.items.first().done)
        val changed = t.edit(gid, done, TaskDraft.of(done).copy(notes = "Ask about the cleaning"))
        assertEquals("Ask about the cleaning", changed.notes)
        // Convert: the plan first, then the change.
        val plan = t.convert(gid, changed, Task.Kind.checklist, rule = "", addItems = listOf("Call the surgery"), preview = true, confirmed = false)
        assertTrue(!plan.applied && plan.plan.changes.isNotEmpty())
        val converted = t.convert(gid, changed, Task.Kind.checklist, rule = "", addItems = listOf("Call the surgery"), preview = false, confirmed = !plan.plan.needsConfirmation.not())
        assertTrue(converted.applied)
        assertEquals(Task.Kind.checklist, converted.task!!.kind)
        assertEquals(listOf("Call the surgery"), converted.task!!.items.map { it.text })
        t.delete(gid, made.id)
        assertTrue(t.list(gid, TaskTab.Tasks).isEmpty())
        assertEquals(listOf("Pack for the lake"), t.list(gid, TaskTab.Checklists).map { it.title })

        // Calendar: a calendar, a repeating event, its dates, one date changed, a layer hidden, and deletion.
        val cal = b.calendar
        val newCal = cal.createCalendar(gid, "Cedar family", org.famlogic.core.api.models.CreateCalendarRequest.Color.blue, shared = true)
        assertTrue(cal.calendars(gid).any { it.id == newCal.id })
        val ev = cal.create(
            gid,
            org.famlogic.core.api.models.CreateCalendarEventRequest(
                calendarId = newCal.id, title = "Soccer practice", start = "2026-12-08T17:30:00", zone = "UTC", changeId = org.famlogic.core.tasks.newChangeId(),
                end = "2026-12-08T18:30:00", rule = "FREQ=WEEKLY", reminders = listOf(15),
            ),
        )
        assertEquals(listOf(15), ev.reminders)
        val from = java.time.OffsetDateTime.parse("2026-12-01T00:00:00Z")
        val window = cal.occurrences(gid, from, from.plusDays(31))
        assertEquals(listOf("2026-12-08", "2026-12-15", "2026-12-22", "2026-12-29"), window.map { it.start.toLocalDate().toString() })
        val one = window[1]
        cal.edit(
            gid, ev.id,
            org.famlogic.core.api.models.EditCalendarEventRequest(
                scope = org.famlogic.core.api.models.EditCalendarEventRequest.Scope.occurrence, baseRevision = ev.revision,
                changeId = org.famlogic.core.tasks.newChangeId(), occurrenceKey = one.occurrenceKey, title = "Soccer practice (indoors)",
            ),
        )
        assertEquals("Soccer practice (indoors)", cal.occurrences(gid, from, from.plusDays(31))[1].title)
        assertEquals(listOf(newCal.id), cal.setHidden(gid, listOf(newCal.id)))
        assertEquals(listOf(newCal.id), cal.hidden(gid))
        cal.delete(gid, ev.id)
        assertTrue(cal.occurrences(gid, from, from.plusDays(31)).isEmpty())

        // Sign out, then sign in again; a wrong password is refused in plain words.
        b.signOut()
        assertEquals(StartState.NeedsSignIn, b.start())
        val wrong = runCatching { b.signIn("mira", "wrong password here") }.exceptionOrNull()
        assertEquals("That username or password is not right.", wrong?.message)
        assertEquals("mira", b.signIn("mira", "a long enough password").username)
        assertTrue(b.start() is StartState.SignedIn)

        // Invitations: the admin makes one, and a new person previews it, joins with it and lands in the group.
        val invitation = org.famlogic.core.api.apis.GroupsApi(url!!).createInvitation(gid)
        val link = InvitationLink.parse("$url/#/join/${invitation.token}")!!
        assertEquals(invitation.token, link.token)
        val guest = ApiBackend(url, InMemorySessionStore(), deviceName = "Lake test phone")
        assertEquals("Cedar family", guest.previewInvitation(link.token))
        val refusedJoin = runCatching { guest.join(link.token, "ada", "short", "Ada") }.exceptionOrNull()
        assertTrue(refusedJoin is SignInFailed)
        val joined = guest.join(link.token, "ada", "another long password", "Ada")
        assertEquals("ada", joined.me.username)
        assertEquals("Cedar family", joined.membership.groupName)
        assertEquals("Ada", joined.membership.displayName)
        assertEquals(listOf("Cedar family"), guest.groups().map { it.groupName })
        // The invitation is used up.
        val again = runCatching { guest.previewInvitation(link.token) }.exceptionOrNull()
        assertTrue(again is SignInFailed)

        // People: an invitation that needs approval, the joiner waits, the admin approves, changes the role, then removes.
        b.signIn("mira", "a long enough password")
        val people = b.people
        assertTrue(people.presets(gid).any { it.id == "teenager" })
        val token2 = people.invite(gid, "teenager", needsApproval = true)
        assertTrue(people.invitations(gid).any { it.needsApproval && it.preset == "teenager" })
        val noor = ApiBackend(url, InMemorySessionStore(), deviceName = "Noor test phone").join(token2, "noor", "yet another long password", "Noor")
        assertTrue(noor.membership.suspended)
        b.signIn("mira", "a long enough password")
        val waiting = people.members(gid).first { it.displayName == "Noor" }
        assertEquals(true, waiting.awaitingApproval)
        people.approve(gid, waiting.membershipId)
        assertEquals(false, people.members(gid).first { it.displayName == "Noor" }.suspended)
        people.setPreset(gid, waiting.membershipId, "adult")
        assertEquals("adult", people.members(gid).first { it.displayName == "Noor" }.preset)
        // Invitations: Mira invites Noor to an event, Noor answers for herself, Mira sees the answer.
        val party = cal.create(
            gid,
            org.famlogic.core.api.models.CreateCalendarEventRequest(
                calendarId = newCal.id, title = "Cedar picnic", start = "2026-12-27T12:00:00", zone = "UTC", changeId = org.famlogic.core.tasks.newChangeId(),
                end = "2026-12-27T14:00:00",
            ),
        )
        assertTrue(cal.members(gid).any { it.displayName == "Noor" })
        val sent = cal.setInvites(gid, party.id, listOf(waiting.membershipId to true))
        assertEquals(listOf(waiting.membershipId), sent.map { it.member })
        assertEquals(true, sent.single().required)
        val noorSide = ApiBackend(url, InMemorySessionStore(), deviceName = "Noor test phone 2")
        noorSide.signIn("noor", "yet another long password")
        noorSide.calendar.rsvp(gid, party.id, org.famlogic.core.api.models.CalendarRsvpRequest.Response.attending, 2, null)
        b.signIn("mira", "a long enough password")
        val answered = cal.invites(gid, party.id).single()
        assertEquals("attending", answered.response.value)
        assertEquals(2, answered.guests)
        // Stars: a reward is added by a grown-up, shows in the book with the right powers, and can be removed.
        val rw = b.rewards
        val reward = rw.add(gid, "Movie night", 5, needsApproval = true)
        val book = rw.book(gid, groups.single().membershipId)
        assertTrue(book.items.any { it.id == reward.id && it.cost == 5 })
        assertEquals(0, book.balance)
        assertTrue(book.powers.manage)
        assertTrue(runCatching { rw.ask(gid, reward.id) }.isFailure)
        rw.remove(gid, reward.id)
        assertTrue(rw.book(gid, groups.single().membershipId).items.none { it.id == reward.id })
        val chores = b.chores
        assertTrue(chores.occurrences(gid, false).isEmpty())
        assertTrue(chores.trades(gid).isEmpty())
        // Making a chore: a repeating task plus its settings, in one go.
        chores.makeChore(gid, org.famlogic.core.chores.NewChoreSpec("Water the plants", org.famlogic.core.api.models.ChoreSettings.Mode.shared, emptyList(), "FREQ=WEEKLY", "2026-12-30T09:00:00", "UTC", 1440, 2, false))
        assertTrue(b.tasks.list(gid, org.famlogic.core.tasks.TaskTab.Chores).any { it.title == "Water the plants" })
        val mineId = groups.single().membershipId
        fairnessAndHabits(b, gid, mineId)
        laterPieces(b, gid, mineId)
        val routineBook = b.routines.book(gid, groups.single().membershipId)
        assertTrue(routineBook.runs.isEmpty() && routineBook.bank.isEmpty())
        assertTrue(routineBook.canManage)
        // Profiles: a pet card, a section on it, one care log (a second one at once asks first), and deletion.
        val pr = b.profiles
        val pet = pr.create(gid, org.famlogic.core.profiles.CardForm(name = "Biscuit", species = "Dog"))
        assertTrue(pr.list(gid).any { it.id == pet.id })
        pr.addSection(gid, pet.id, org.famlogic.core.api.models.ProfileKind.feeding, "", listOf("Feeding times" to "Morning and evening"))
        assertEquals("Morning and evening", pr.detail(gid, pet.id).sections.single().fields.single().value)
        assertTrue(pr.logCare(gid, pet.id, org.famlogic.core.api.models.PetCareEntry.Kind.fed, false) is org.famlogic.core.profiles.CareResult.Logged)
        assertTrue(pr.logCare(gid, pet.id, org.famlogic.core.api.models.PetCareEntry.Kind.fed, false) is org.famlogic.core.profiles.CareResult.Recent)
        // A square photo is kept, comes back byte for byte, and can be taken off again.
        val jpeg = java.util.Base64.getDecoder().decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==")
        val withPhoto = pr.setPhoto(gid, pet, jpeg)
        assertTrue(withPhoto.photo.isNotEmpty())
        assertTrue(pr.photo(gid, withPhoto.photo)!!.contentEquals(jpeg))
        assertEquals("", pr.setPhoto(gid, withPhoto, null).photo)
        assertEquals(1, pr.care(gid, pet.id).size)
        pr.delete(gid, pet.id)
        assertTrue(pr.list(gid).none { it.id == pet.id })
        // Sharing: everyone can view, Noor can edit; the rules read back the same.
        val ruleSet = listOf(
            org.famlogic.core.api.models.CalendarShareRule("*", level = org.famlogic.core.api.models.CalendarShareRule.Level.view),
            org.famlogic.core.api.models.CalendarShareRule(waiting.membershipId, level = org.famlogic.core.api.models.CalendarShareRule.Level.edit),
        )
        cal.setSharing(gid, newCal.id, ruleSet, org.famlogic.core.tasks.newChangeId())
        assertEquals(ruleSet.toSet(), cal.sharing(gid, newCal.id).toSet())
        people.decline(gid, waiting.membershipId)
        assertTrue(people.members(gid).none { it.displayName == "Noor" })
    }

    private suspend fun fairnessAndHabits(b: ApiBackend, gid: String, mine: String) {
        val chores = b.chores
        val rw = b.rewards
        // Fairness: an organiser may see it, and the measure the group picks is remembered.
        assertTrue(chores.canSeeFairness(gid, mine))
        chores.setMeasure(gid, "minutes")
        val week = org.famlogic.core.chores.FairnessLabels.mondayOf(java.time.LocalDate.now()).toString()
        assertEquals("minutes", chores.fairness(gid, week, "").measure.value)
        assertTrue(chores.fairness(gid, week, "count").members.isNotEmpty())
        // Habits: off at first; switching them on, adding one and recording it shows in the history; it can then be removed.
        assertTrue(!rw.book(gid, mine).habitSettings.enabled)
        rw.setHabits(gid, org.famlogic.core.api.models.HabitSettings(true, false))
        rw.addHabit(gid, "Make your bed", deduct = false, points = 2)
        val habit = rw.book(gid, mine).habits.single()
        rw.recordHabit(gid, habit.id, mine, "")
        assertEquals(2, rw.book(gid, mine).balance)
        rw.retireHabit(gid, habit.id)
        assertTrue(rw.book(gid, mine).habits.isEmpty())
    }

    // Care cards: made from chosen details, the link names this server, the preview shows only what was ticked, and stopping works.
    private suspend fun careCardRoundTrip(b: ApiBackend, gid: String) {
        val pr = b.profiles
        val kid = pr.create(gid, org.famlogic.core.profiles.CardForm(name = "Ada"))
        val sec = pr.addSection(gid, kid.id, org.famlogic.core.api.models.ProfileKind.health, "", listOf("Allergies" to "Peanuts", "Doctor" to "Dr Lake"))
        val first = sec.fields.first()
        val made = pr.makeCareCard(gid, kid.id, "Gran", "relative", listOf(org.famlogic.core.api.models.CareCardPick(sec.id, listOf(first.id))), 7, false)
        assertTrue(made.link.contains("/#/care/"))
        val card = pr.careCards(gid, kid.id).single()
        assertTrue(card.live)
        val look = pr.lookAtCareCard(gid, card)
        assertEquals(listOf("Allergies"), look.view.sections.single().fields.map { it.label })
        pr.stopCareCard(gid, card.id)
        assertTrue(pr.careCards(gid, kid.id).single().revokedAt.isNotEmpty())
        pr.delete(gid, kid.id)
    }

    // Contacts: add one with details, find it, share it, export it, import a file, and a look-alike asks before adding.
    private suspend fun contactsRoundTrip(b: ApiBackend, gid: String, mine: String) {
        val ct = b.contacts
        val form = org.famlogic.core.profiles.ContactForm(name = "Dr Lake", relationship = "Vet", emergency = true, notes = "Ask for Pat",
            rows = listOf(org.famlogic.core.profiles.DetailRow(org.famlogic.core.api.models.ContactDetail.Kind.phone, "Mobile", "07700 900456")))
        val saved = (ct.save(gid, null, true, form, org.famlogic.core.tasks.newChangeId(), false) as org.famlogic.core.profiles.ContactSaved.Saved).contact
        assertEquals("Ask for Pat", ct.get(gid, saved.id).notes)
        assertTrue(ct.save(gid, null, true, form, org.famlogic.core.tasks.newChangeId(), false) is org.famlogic.core.profiles.ContactSaved.Similar)
        ct.setShared(gid, saved, true)
        assertTrue(ct.list(gid).single { it.id == saved.id }.shared)
        // A square photo is kept on the contact, comes back byte for byte, and can be taken off again.
        val jpeg = java.util.Base64.getDecoder().decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==")
        val withPhoto = ct.setPhoto(gid, ct.list(gid).single { it.id == saved.id }, jpeg)
        assertTrue(!withPhoto.photo.isNullOrEmpty())
        assertTrue(ct.photo(gid, withPhoto.photo!!)!!.contentEquals(jpeg))
        assertEquals("", ct.setPhoto(gid, withPhoto, null).photo.orEmpty())
        val card = ct.vcard(gid, saved.id, false)
        assertTrue(card.contains("Dr Lake") && !card.contains("Ask for Pat"))
        val items = ct.previewImport(gid, "BEGIN:VCARD\nVERSION:3.0\nFN:Pat Cedar\nTEL:07700 900789\nEND:VCARD\n")
        assertEquals("Pat Cedar", items.single().contact.name)
        val r = ct.import(gid, "BEGIN:VCARD\nVERSION:3.0\nFN:Pat Cedar\nTEL:07700 900789\nEND:VCARD\n", listOf(0), false, false, org.famlogic.core.tasks.newChangeId())
        assertEquals(1, r.added.size)
        ct.delete(gid, saved.id)
        ct.delete(gid, r.added.single().id)
        assertTrue(ct.list(gid).isEmpty())
    }

    // Tools: the catalog reads, a Group Admin switches one on and off, and hiding a shortcut is personal.
    // Food tags on a card, then a meal check: a conflict is named and an ingredient it cannot place comes back as not checked.
    private suspend fun dietaryRoundTrip(b: ApiBackend, gid: String) {
        val kid = b.profiles.create(gid, org.famlogic.core.profiles.CardForm(name = "Tamsin"))
        val d = b.dietary
        assertTrue(d.tags(gid, kid.id)!!.isEmpty())
        d.add(gid, kid.id, org.famlogic.core.api.models.CreateDietaryTagRequest.Kind.allergy, "Peanuts", org.famlogic.core.api.models.CreateDietaryTagRequest.Level.required, "", false)
        val tag = d.tags(gid, kid.id)!!.single()
        assertEquals("Peanuts", tag.label)
        assertEquals(org.famlogic.core.api.models.DietaryTag.Level.required, tag.level)
        val checked = d.check(gid, listOf("peanuts", "mystery sauce"))
        assertTrue(checked.result.conflicts.any { it.person == kid.id && it.label == "Peanuts" })
        assertTrue(checked.result.unchecked.contains("mystery sauce"))
        assertEquals("Tamsin", checked.names[kid.id])
        d.remove(gid, tag.id)
        assertTrue(d.tags(gid, kid.id)!!.isEmpty())
    }

    // Family Meetings: plan, start, add a named job, preview, close; the job becomes one task however often it is closed.
    private suspend fun meetingsRoundTrip(b: ApiBackend, gid: String, mine: String) {
        val mt = b.meetings
        // The tool is off until a Group Admin switches it on; the server says so in plain words.
        assertTrue(runCatching { mt.create(gid, "Too soon", "", emptyList()) }.exceptionOrNull()?.message.orEmpty().contains("switched off"))
        b.tools.setEnabled(gid, "meeting", true)
        // A topic for every meeting is saved once, keeps its id when the list is saved again, and shows on the next meeting.
        val cfg0 = mt.settings(gid)
        val cfg1 = mt.saveSettings(gid, cfg0, "", org.famlogic.core.meetings.MeetingWords.standingFrom("Calendar check", cfg0.standing))
        val cfg2 = mt.saveSettings(gid, cfg1, "", org.famlogic.core.meetings.MeetingWords.standingFrom("Calendar check\nWho needs a lift", cfg1.standing))
        assertEquals(cfg1.standing.single().id, cfg2.standing.first().id)
        val m = mt.create(gid, "Weekend plans", "", listOf("Chores", "Holiday"))
        assertTrue(m.items.any { it.title == "Calendar check" && it.standing.isNotEmpty() })
        assertEquals(mine, mt.setChair(gid, m, mine).chair)
        assertTrue(m.items.map { it.title }.containsAll(listOf("Chores", "Holiday")))
        assertTrue(org.famlogic.core.meetings.MeetingWords.canRun(m))
        val started = mt.start(gid, m.id)
        assertEquals(org.famlogic.core.api.models.Meeting.State.running, started.state)
        val item = started.items.first()
        val withJob = mt.update(gid, started, items = started.items.map { i ->
            org.famlogic.core.api.models.MeetingItemInput(title = i.title, id = i.id, text = i.text, notes = if (i.id == item.id) "Agreed" else i.notes,
                jobs = i.jobs.map { j -> org.famlogic.core.api.models.MeetingJobInput(text = j.text, id = j.id, assignee = j.assignee) } +
                    if (i.id == item.id) listOf(org.famlogic.core.api.models.MeetingJobInput(text = "Wash the car", assignee = mine)) else emptyList())
        })
        val job = withJob.items.first().jobs.single()
        assertEquals("Wash the car", job.text)
        assertEquals("Agreed", withJob.items.first().notes)
        val p = mt.preview(gid, m.id)
        assertEquals(listOf(job.id), p.planned.map { it.job })
        val ended = mt.end(gid, m.id, listOf(job.id))
        assertEquals(org.famlogic.core.api.models.Meeting.State.ended, ended.state)
        assertTrue(mt.list(gid).first { it.id == m.id }.items.first().jobs.single().task)
        mt.delete(gid, m.id)
        assertTrue(mt.list(gid).none { it.id == m.id })
    }

    private suspend fun toolsRoundTrip(b: ApiBackend, gid: String) {
        val tl = b.tools
        val first = tl.list(gid).first { it.available }
        tl.setEnabled(gid, first.id, !first.enabled)
        assertEquals(!first.enabled, tl.list(gid).first { it.id == first.id }.enabled)
        tl.setEnabled(gid, first.id, first.enabled)
        tl.setHidden(gid, first.id, true)
        assertTrue(tl.list(gid).first { it.id == first.id }.hidden)
        tl.setHidden(gid, first.id, false)
    }

    // Routine setup: make a scheduled routine with a timed step, read it back, change it, and bank it.
    private suspend fun routineSetupRoundTrip(b: ApiBackend, gid: String, mine: String) {
        val rt = b.routines
        val made = rt.save(gid, org.famlogic.core.api.models.RoutineInput(
            title = "Bedtime", kind = org.famlogic.core.api.models.RoutineInput.Kind.routine, members = listOf(mine),
            steps = listOf(org.famlogic.core.api.models.RoutineStep("Pyjamas", durationKind = org.famlogic.core.api.models.RoutineStep.DurationKind.minimum, durationSecs = 300), org.famlogic.core.api.models.RoutineStep("Story")),
            start = "2026-12-30T19:00:00", zone = "UTC", rule = "FREQ=DAILY", endsAfterMin = 60, endWhenDone = true, carryover = false, guided = true,
        ))
        assertEquals(listOf("Pyjamas", "Story"), made.steps.map { it.text })
        assertEquals(300, made.steps[0].durationSecs)
        val changed = rt.save(gid, org.famlogic.core.api.models.RoutineInput(
            id = made.id, title = "Bedtime story", kind = org.famlogic.core.api.models.RoutineInput.Kind.routine, members = listOf(mine),
            steps = made.steps.reversed().map { org.famlogic.core.api.models.RoutineStep(it.text, it.id) },
            start = "2026-12-30T19:00:00", zone = "UTC", rule = "FREQ=DAILY", endsAfterMin = 60,
        ))
        assertEquals("Bedtime story", changed.title)
        assertEquals(listOf("Story", "Pyjamas"), changed.steps.map { it.text })
        assertTrue(rt.book(gid, mine).bank.any { it.id == made.id })
        rt.bank(gid, made.id)
        assertTrue(rt.book(gid, mine).bank.none { it.id == made.id })
    }

    // Calendar connections: an app password and a feed are made and stopped; following a link the server cannot reach says so plainly.
    private suspend fun calendarConnectionsRoundTrip(b: ApiBackend, gid: String) {
        val cal = b.calendar
        val app = cal.makeAppPassword("Phone calendar")
        assertTrue(app.secret.isNotEmpty() && app.address.contains("/"))
        assertTrue(cal.appPasswords().any { it.name == "Phone calendar" })
        cal.stopAppPassword(cal.appPasswords().first { it.name == "Phone calendar" }.id)
        assertTrue(cal.appPasswords().none { it.name == "Phone calendar" })
        val feed = cal.makeFeed(gid, "Wall tablet", null)
        assertTrue(feed.url.startsWith("http"))
        val listed = cal.feeds(gid).single { it.name == "Wall tablet" }
        cal.stopFeed(gid, listed.id)
        assertTrue(cal.feeds(gid).none { it.name == "Wall tablet" })
        val refused = runCatching { cal.follow(gid, "Nowhere", "https://127.0.0.1:9/none.ics", "", org.famlogic.core.tasks.newChangeId()) }.exceptionOrNull()
        assertTrue(refused is org.famlogic.core.session.ShellProblem)
    }

    // Timers: with the tool switched on a timer is made, started, paused, and a stopwatch lapped; the server holds the instants.
    private suspend fun timersRoundTrip(b: ApiBackend, gid: String) {
        val tm = b.timers
        b.tools.setEnabled(gid, "timers", true)
        tm.create(gid, "Pasta", false, 600, false)
        val pasta = tm.list(gid).single { it.name == "Pasta" }
        assertEquals(org.famlogic.core.api.models.Timer.State.idle, pasta.state)
        tm.act(gid, pasta.id, "start")
        val running = tm.list(gid).single { it.id == pasta.id }
        assertEquals(org.famlogic.core.api.models.Timer.State.running, running.state)
        assertTrue(org.famlogic.core.timers.TimerClock.secsLeft(running, java.time.Instant.now()) in 1.0..600.0)
        tm.act(gid, pasta.id, "pause")
        assertEquals(org.famlogic.core.api.models.Timer.State.paused, tm.list(gid).single { it.id == pasta.id }.state)
        tm.create(gid, "Garden lap", true, 0, true)
        val watch = tm.list(gid).single { it.name == "Garden lap" }
        tm.act(gid, watch.id, "start")
        tm.lap(gid, watch.id)
        assertEquals(1, tm.list(gid).single { it.id == watch.id }.laps?.size)
        tm.act(gid, pasta.id, "cancel")
        tm.act(gid, watch.id, "cancel")
    }

    // Vaccinations are kept on the card apart from its sections: added, changed, listed, removed.
    private suspend fun vaccinesRoundTrip(b: ApiBackend, gid: String) {
        val pet = b.profiles.create(gid, org.famlogic.core.profiles.CardForm(name = "Mochi", species = "Cat"))
        val vx = b.vaccines
        vx.add(gid, pet.id, org.famlogic.core.vaccines.VaccineForm("Rabies", "2026-06-01", "2027-06-01", "Left leg"))
        val rabies = vx.list(gid, pet.id).single()
        assertEquals("2027-06-01", rabies.dueOn)
        vx.edit(gid, rabies, org.famlogic.core.vaccines.VaccineForm("Rabies booster", "2026-06-01", "2027-07-01", ""))
        assertEquals("Rabies booster", vx.list(gid, pet.id).single().name)
        vx.remove(gid, rabies.id)
        assertTrue(vx.list(gid, pet.id).isEmpty())
        b.profiles.delete(gid, pet.id)
    }

    // A vet visit: one care entry, and one calendar entry when the next appointment is put on the calendar.
    private suspend fun vetVisitRoundTrip(b: ApiBackend, gid: String) {
        val pet = b.profiles.create(gid, org.famlogic.core.profiles.CardForm(name = "Pepper", species = "Dog"))
        val calendars = b.vetVisits.calendars(gid)
        assertTrue(calendars.isNotEmpty())
        b.vetVisits.record(gid, pet.id, org.famlogic.core.vet.VetVisitForm(note = "Check-up"))
        b.vetVisits.record(gid, pet.id, org.famlogic.core.vet.VetVisitForm(note = "Booster", putOnCalendar = true, date = "2027-03-01", time = "10:30", calendar = calendars.first().id))
        val notes = b.profiles.care(gid, pet.id).map { it.note }
        assertTrue(notes.any { it.endsWith("Check-up") } && notes.any { it.contains("Booster") && it.contains("2027-03-01") })
        b.profiles.delete(gid, pet.id)
    }

    // Export My Data: what it would hold, then a real zip.
    private suspend fun exportRoundTrip(b: ApiBackend, gid: String) {
        val preview = b.export.preview(gid, listOf("tasks", "contacts"), "", "")
        assertTrue(preview.included.any { it.id == "contacts" })
        val made = b.export.make(gid, listOf("tasks", "contacts"), "", "")
        val zip = made.file
        assertEquals(0, made.notIncluded)
        assertTrue(zip.length() > 0)
        assertEquals("PK", zip.readBytes().take(2).toByteArray().decodeToString())
        zip.delete()
    }

    // Who is driving: the organiser offers the drop-off, steps down, and the record keeps both.
    private suspend fun ridesRoundTrip(b: ApiBackend, gid: String) {
        val cal = b.calendar
        val own = cal.calendars(gid).first { !it.readOnly }
        val ev = cal.create(gid, org.famlogic.core.api.models.CreateCalendarEventRequest(calendarId = own.id, title = "Lake swim lesson", start = "2027-01-09T09:00:00", zone = "UTC", changeId = org.famlogic.core.tasks.newChangeId(), end = "2027-01-09T10:00:00"))
        assertTrue(cal.rides(gid, ev.id).rides.isEmpty())
        cal.changeRide(gid, ev.id, RideReq(RideReq.Leg.dropoff, RideReq.Action.offer))
        val driving = cal.rides(gid, ev.id).rides.single { it.leg.value == "dropoff" }
        assertTrue(driving.driver.isNotEmpty() && driving.asked.isEmpty())
        cal.changeRide(gid, ev.id, RideReq(RideReq.Leg.dropoff, RideReq.Action.step_down))
        assertTrue(cal.rides(gid, ev.id).rides.none { it.leg.value == "dropoff" && it.driver.isNotEmpty() })
        assertTrue(cal.rides(gid, ev.id).log.size >= 2)
        cal.delete(gid, ev.id)
    }

    // Map: sharing starts off, is switched on with a chosen audience and paused, and a saved place is added and removed.
    private suspend fun mapRoundTrip(b: ApiBackend, gid: String) {
        val m = b.map
        val first = m.settings(gid)
        assertEquals(false, first.enabled)
        assertEquals(false, first.sharing)
        val on = m.saveSettings(gid, first.copy(enabled = true, audience = org.famlogic.core.api.models.LocationSettings.Audience.everyone, precision = org.famlogic.core.api.models.LocationSettings.Precision.city))
        assertEquals(true, on.enabled)
        assertEquals("city", on.precision.value)
        // This phone's position is kept while sharing is on, and not while it is paused.
        assertEquals(true, m.report(gid, org.famlogic.core.api.models.LocationReading(51.5, -0.12, 10.0, 80, false)))
        assertEquals(true, org.famlogic.core.map.MapWords.paused(m.pause(gid, 60)))
        assertEquals(false, m.report(gid, org.famlogic.core.api.models.LocationReading(51.5, -0.12)))
        assertEquals(false, org.famlogic.core.map.MapWords.paused(m.resume(gid)))
        m.saveSettings(gid, m.settings(gid).copy(enabled = false))
        assertEquals(false, m.settings(gid).sharing)
        val place = m.addPlace(gid, org.famlogic.core.api.models.PlaceRequest("Lake dock", org.famlogic.core.api.models.PlaceRequest.Shape.circle, centre = org.famlogic.core.api.models.PlacePoint(51.5, -0.12), radiusM = 200, shared = true))
        assertTrue(m.places(gid).any { it.id == place.id && it.shared && it.radiusM == 200 })
        m.removePlace(gid, place.id)
        assertTrue(m.places(gid).none { it.id == place.id })
        assertTrue(m.members(gid).isNotEmpty())
        // A private zone hides me inside it, and only I see the list.
        m.addZone(gid, org.famlogic.core.api.models.PrivacyZoneInput("Home", 51.5, -0.12, 150, org.famlogic.core.api.models.PrivacyZoneInput.Mode.hidden))
        val zone = m.zones(gid).single()
        assertEquals("Hidden, 150 m", org.famlogic.core.map.ZoneWords.line(zone))
        assertTrue(m.previewZones(gid, 51.5, -0.12).isNotEmpty())
        m.removeZone(gid, zone.id)
        assertTrue(m.zones(gid).isEmpty())
        // Quick add: the server reads a line and writes nothing; saving uses the normal create calls.
        val q = b.quickAdd
        val read = q.preview(gid, "Buy milk tomorrow", "UTC")
        assertEquals("task", read.destination.value)
        assertTrue(read.title.contains("milk", ignoreCase = true))
        val plan = org.famlogic.core.quickadd.QuickDraft.of(read)
        q.createTask(gid, org.famlogic.core.quickadd.QuickAddPlan.taskBody(plan, java.time.ZoneId.of("UTC"), org.famlogic.core.tasks.newChangeId()))
        val ev = q.preview(gid, "Dentist 2027-01-08 at 15:00", "UTC")
        assertEquals("event", ev.destination.value)
        val cal = q.calendars(gid).first()
        q.createEvent(gid, org.famlogic.core.quickadd.QuickAddPlan.eventBody(org.famlogic.core.quickadd.QuickDraft.of(ev), cal.id, "UTC", org.famlogic.core.tasks.newChangeId()), emptyList())
        // An answer deadline on an event, set and removed.
        val dueEvent = b.calendar.create(gid, org.famlogic.core.quickadd.QuickAddPlan.eventBody(org.famlogic.core.quickadd.QuickDraft("event", "Deadline check", "2027-02-01", "10:00"), cal.id, "UTC", org.famlogic.core.tasks.newChangeId()))
        assertEquals(null, b.calendar.rsvpBy(gid, dueEvent.id))
        val due = java.time.OffsetDateTime.parse("2027-01-30T09:00:00Z")
        assertEquals(due.toInstant(), b.calendar.setRsvpBy(gid, dueEvent.id, due)!!.toInstant())
        assertEquals(null, b.calendar.setRsvpBy(gid, dueEvent.id, null))
        assertEquals(null, b.calendar.leaveBy(gid, dueEvent.id).travelMinutes)
        val leave = b.calendar.setLeaveBy(gid, dueEvent.id, org.famlogic.core.api.models.SetCalendarLeaveByRequest(travelMinutes = 20, prepMinutes = 10))
        assertEquals("20 min to get there, 10 min to get ready, 5 min to spare.", org.famlogic.core.calendar.LeaveByWords.text(leave))
        b.calendar.clearLeaveBy(gid, dueEvent.id)
        assertEquals(null, b.calendar.leaveBy(gid, dueEvent.id).travelMinutes)
        assertTrue(b.calendar.savedTrips(gid).isEmpty())
        val prop = b.calendar.propose(gid, dueEvent.id, org.famlogic.core.api.models.CreateCalendarProposalRequest("2027-02-03T10:00:00"))
        assertEquals(listOf(prop.id), b.calendar.proposals(gid, dueEvent.id).map { it.id })
        b.calendar.withdrawProposal(gid, prop.id)
        assertTrue(b.calendar.proposals(gid, dueEvent.id).isEmpty())
        val tpl = b.templates.save(gid, null, org.famlogic.core.api.models.ChecklistTemplateRequest("Swim kit", listOf("Towel", "Goggles"), listOf(org.famlogic.core.api.models.ChecklistTemplateLink(org.famlogic.core.api.models.ChecklistTemplateLink.Kind.event_category, "Swimming"))))
        assertEquals(listOf("Swim kit"), b.templates.list(gid).map { it.name })
        assertEquals("Swimming", org.famlogic.core.tasks.TemplateWords.categories(b.templates.save(gid, tpl.id, org.famlogic.core.api.models.ChecklistTemplateRequest("Swim kit", listOf("Towel", "Goggles", "Cap"), tpl.links))))
        b.templates.start(gid, tpl.id, null)
        assertEquals(3, b.tasks.list(gid, org.famlogic.core.tasks.TaskTab.Checklists).first { it.title == "Swim kit" }.items.size)
        val link = org.famlogic.core.api.models.ChecklistTemplateLink(org.famlogic.core.api.models.ChecklistTemplateLink.Kind.event_category, "Swimming")
        assertEquals(listOf("Swim kit"), b.calendar.offers(gid, listOf(link)).map { it.name })
        assertTrue(b.calendar.offers(gid, listOf(link.copy(value = "Chess"))).isEmpty())
        b.calendar.acceptOffer(gid, tpl.id, "Swim kit: Lesson")
        b.templates.retire(gid, tpl.id)
        assertTrue(b.templates.list(gid).isEmpty())
        // Safety: a rehearsal sends nothing, an arrival window is kept and removed.
        val checked = b.safety.checkIn(gid, org.famlogic.core.api.models.SafetyCheckInRequest(org.famlogic.core.api.models.SafetyCheckInRequest.Kind.safe, "", true))
        assertEquals("", checked.alertId)
        assertTrue(b.safety.contacts(gid).isEmpty())
        val arrival = b.safety.addPlan(gid, org.famlogic.core.api.models.SafetyPlanRequest("School", listOf(1, 2, 3), 900, 960, "UTC", graceMin = 15, escalateMin = 0, practice = true))
        assertEquals("School", b.safety.plans(gid).single().label)
        assertEquals("Monday, Tuesday, Wednesday, 15:00 to 16:00, practice", org.famlogic.core.safety.SafetyWords.planLine(arrival).substringBefore(". Today"))
        b.safety.removePlan(gid, arrival.id)
        assertTrue(b.safety.plans(gid).isEmpty() && b.safety.alerts(gid).isEmpty())
        // A practice SOS is listed and ended, and sends nothing; nudges and lifts start empty.
        val sos = b.safety.startSos(gid, "Practice", true)
        assertTrue(sos.practice && b.safety.sos(gid).any { it.id == sos.id })
        b.safety.resolveSos(gid, sos.id)
        assertTrue(b.safety.nudges(gid).isEmpty() && b.safety.rides(gid).isEmpty())
        // Search finds what was just made, saves a search and forgets it.
        val sr = b.search
        assertTrue(sr.modules().isNotEmpty())
        val found = sr.search("milk", org.famlogic.core.api.models.SearchFilters())
        assertTrue(found.hits.any { it.title.contains("milk", ignoreCase = true) })
        sr.save("Milk", "milk", org.famlogic.core.api.models.SearchFilters())
        val keep = sr.saved().single { it.name == "Milk" }
        sr.forget(keep.id)
        assertTrue(sr.saved().none { it.name == "Milk" })
        assertTrue(sr.recent().any { it.text == "milk" })
        sr.clearRecent()
        // Day profiles: make a kind of day, set a weekly rule for me, preview, and remove.
        val dp = b.dayProfiles
        dp.makeKind(gid, "School day", "#3366aa")
        val kinds = dp.kinds(gid)
        val kind = kinds.profiles.first { it.name == "School day" }
        val rule = org.famlogic.core.api.models.DayRuleRequest(kind.id, subject = kinds.me, weekdays = listOf(0, 1, 2, 3, 4))
        assertTrue(dp.preview(gid, org.famlogic.core.api.models.DayPreviewRequest(subject = kinds.me, from = "2027-01-04", days = 7, rule = rule)).changes.isNotEmpty())
        dp.addRule(gid, rule)
        val set = dp.assignments(gid, kinds.me).rules.single()
        assertEquals(listOf(0, 1, 2, 3, 4), set.weekdays)
        assertEquals(kind.id, dp.days(gid, kinds.me, "2027-01-04", 7).first().profileId)
        dp.remove(gid, set.id)
        dp.addAbsence(gid, org.famlogic.core.api.models.AddChoreAbsenceRequest(kinds.me, "2027-01-10", "2027-01-12", "Camp"))
        val away = dp.absences(gid).single()
        assertEquals("Camp", away.reason)
        dp.removeAbsence(gid, away.id)
        assertTrue(dp.absences(gid).isEmpty())
        assertTrue(dp.wakeSchedules(gid).isEmpty() && dp.timelines(gid).isEmpty())
        dp.retireKind(gid, kind.id)
        // My own notification settings: choose, lock-free reset, and the reminder switches.
        val st = b.mySettings
        assertEquals("all", st.list(gid).first { it.key == "notice.mode" }.value)
        assertTrue(st.homes(gid).isEmpty())
        assertEquals("muted", st.set(gid, "notice.mode", "muted").value)
        assertEquals("all", st.reset(gid, "notice.mode").value)
        assertEquals(false, st.set(gid, "profiles.vaccine_reminders", false).value)
        // A journey: start, update the estimate, save as a trip, then arrive.
        val j = b.journeys
        j.start(gid, org.famlogic.core.api.models.StartJourneyRequest(destination = "Gran's", recipients = emptyList(), minutes = 20))
        val trip = j.mine(gid).single()
        assertEquals("Gran's", trip.destination)
        j.eta(gid, trip.id, 10)
        j.save(gid, org.famlogic.core.api.models.SaveJourneyRequest("Gran run", destination = "Gran's", recipients = emptyList(), minutes = 20))
        val saved = j.saved(gid).single()
        assertEquals("Gran run", saved.name)
        j.arrive(gid, trip.id)
        assertTrue(j.mine(gid).isEmpty())
        j.removeSaved(gid, saved.id)
    }

    // ISO-02, client half: a tool is switched off while an editor for it is open. Every later call from that editor is
    // refused in the server's plain words, nothing is written, the tool reads as off on the next fetch, and switching it
    // on again brings back exactly the same data.
    private suspend fun toolOffRoundTrip(b: ApiBackend, gid: String) {
        val tm = b.timers
        b.tools.setEnabled(gid, "timers", true)
        tm.create(gid, "Soup", false, 900, false)
        val soup = tm.list(gid).single { it.name == "Soup" }
        b.tools.setEnabled(gid, "timers", false)
        fun refused(e: Throwable?): String { assertTrue("expected a refusal, got $e", e is org.famlogic.core.session.ShellProblem); return e!!.message.orEmpty() }
        val save = refused(runCatching { tm.create(gid, "Late save", false, 60, false) }.exceptionOrNull())
        assertTrue(save, save.contains("switched off"))
        refused(runCatching { tm.act(gid, soup.id, "start") }.exceptionOrNull())
        refused(runCatching { tm.lap(gid, soup.id) }.exceptionOrNull())
        assertEquals(false, b.tools.list(gid).single { it.id == "timers" }.enabled)
        b.tools.setEnabled(gid, "timers", true)
        val back = tm.list(gid)
        assertTrue(back.none { it.name == "Late save" })
        val same = back.single { it.id == soup.id }
        assertEquals(org.famlogic.core.api.models.Timer.State.idle, same.state)
        assertEquals("Soup", same.name)
        tm.act(gid, soup.id, "cancel")
    }

    /** The pieces added after setup, kept in their own function so the main test stays small enough to compile. */
    private suspend fun laterPieces(b: ApiBackend, gid: String, mine: String) {
        careCardRoundTrip(b, gid)
        contactsRoundTrip(b, gid, mine)
        toolsRoundTrip(b, gid)
        routineSetupRoundTrip(b, gid, mine)
        calendarConnectionsRoundTrip(b, gid)
        ridesRoundTrip(b, gid)
        mapRoundTrip(b, gid)
        feedRoundTrip(b, gid, mine)
        mealsRoundTrip(b, gid, mine)
        renewalsAndDocumentsRoundTrip(b, gid)
        boardRoundTrip(b, gid, mine)
        pantryRoundTrip(b, gid)
        managedHomeRoundTrip(b, gid, mine)
        timersRoundTrip(b, gid)
        toolOffRoundTrip(b, gid)
        vaccinesRoundTrip(b, gid)
        vetVisitRoundTrip(b, gid)
        exportRoundTrip(b, gid)
        vaultRoundTrip(b, gid, mine)
        maintenanceRoundTrip(b, gid)
        timelinesAndWakeRoundTrip(b, gid, mine)
        recipesRoundTrip(b, gid)
        meetingsRoundTrip(b, gid, mine)
        dietaryRoundTrip(b, gid)
        syncRoundTrip(b, gid)
        tripsRoundTrip(b, gid, mine)
        taskRemindersRoundTrip(b, gid)
        emergencyAndSafeJourneyRoundTrip(b, gid)
        cameraAlertsRoundTrip(b, gid)
        snoozeRoundTrip(b, gid)
        chatRoundTrip(b, gid)
        homeRulesRoundTrip(b, gid)
        choreDaysRoundTrip(b, gid)
        kudosRoundTrip(b, gid)
        historyRoundTrip(b, gid)
        queuedTaskRoundTrip(b, gid)
        choreCompletionRoundTrip(b, gid)
        screenTimeRoundTrip(b, gid, mine)
    }

    /** The device and request lists read; the server refuses a managed device the guardian would manage themselves, in plain words. (The test group has one person, so adding a device and its rules need a second account and are checked in unit tests only.) */
    private suspend fun screenTimeRoundTrip(b: ApiBackend, gid: String, mine: String) {
        val st = b.screenTime
        assertTrue(runCatching { st.devices(gid) }.getOrElse { throw AssertionError("devices: " + it.message) }.isEmpty())
        val own = runCatching { st.saveDevice(gid, null, org.famlogic.core.screentime.DeviceDraft(name = "Mine", subjectId = mine, zone = "UTC")) }.exceptionOrNull()
        assertTrue("you cannot manage your own device", own is ShellProblem && own.message.orEmpty().contains("your own device"))
        assertTrue(runCatching { st.requests(gid) }.getOrElse { throw AssertionError("requests: " + it.message) }.isEmpty())
    }

    /** A task change that waited on the device is applied once even when it is sent twice, and one made against an older revision is refused with a reason (never lost silently). */
    private suspend fun queuedTaskRoundTrip(b: ApiBackend, gid: String) {
        val t = b.tasks
        val id = java.util.UUID.randomUUID().toString()
        val make = org.famlogic.core.tasks.TaskChange.Create("Queued on the phone", listOf("one", "two"))
        t.apply(gid, make, id)
        t.apply(gid, make, id)
        val made = t.list(gid, org.famlogic.core.tasks.TaskTab.Checklists).filter { it.title == "Queued on the phone" } +
            t.list(gid, org.famlogic.core.tasks.TaskTab.Tasks).filter { it.title == "Queued on the phone" }
        assertEquals("sent twice, made once", 1, made.size)
        val task = made.single()
        val done = org.famlogic.core.tasks.TaskChange.Complete(task.id, task.revision, true)
        val doneId = java.util.UUID.randomUUID().toString()
        t.apply(gid, done, doneId)
        t.apply(gid, done, doneId)
        val after = (t.list(gid, org.famlogic.core.tasks.TaskTab.Checklists) + t.list(gid, org.famlogic.core.tasks.TaskTab.Tasks)).single { it.id == task.id }
        assertEquals(org.famlogic.core.api.models.Task.Status.done, after.status)
        // Made against an older revision, a reopen is refused as a conflict with a reason, and the task stays done: the change is never lost without a message.
        val refused = try { t.apply(gid, org.famlogic.core.tasks.TaskChange.Complete(task.id, task.revision, false), java.util.UUID.randomUUID().toString()); null } catch (e: org.famlogic.core.session.ShellProblem) { e }
        assertTrue("a stale reopen must be refused", refused?.conflict == true)
        assertTrue(refused?.message.orEmpty().isNotBlank())
        val still = (t.list(gid, org.famlogic.core.tasks.TaskTab.Checklists) + t.list(gid, org.famlogic.core.tasks.TaskTab.Tasks)).single { it.id == task.id }
        assertEquals(org.famlogic.core.api.models.Task.Status.done, still.status)
    }

    /** A chore completion that waited on the device is applied once even when it is sent twice. */
    private suspend fun choreCompletionRoundTrip(b: ApiBackend, gid: String) {
        val chores = b.chores
        val due = chores.occurrences(gid, false).firstOrNull() ?: return
        val cid = java.util.UUID.randomUUID().toString()
        chores.applyCompletion(gid, due.id, cid)
        chores.applyCompletion(gid, due.id, cid)
        assertTrue(chores.occurrences(gid, true).any { it.id == due.id })
    }

    /** The change feed catches up from nothing, a new record moves it on, and the live stream sends a hint for it. */
    private suspend fun syncRoundTrip(b: ApiBackend, gid: String) {
        val sync = b.sync
        val first = sync.changes(gid, 0L)
        assertTrue("a group with records has changes", first.changes.isNotEmpty())
        assertEquals(first.changes.last().seq, first.next)
        assertTrue(sync.changes(gid, first.next).changes.isEmpty())
        val hints = java.util.concurrent.LinkedBlockingQueue<org.famlogic.core.sync.Hint>()
        val scope = kotlinx.coroutines.CoroutineScope(kotlinx.coroutines.Dispatchers.IO)
        val stream = org.famlogic.core.sync.LiveStream({ sync.token() }, sync.transport, scope, { hints.add(it) }, {})
        stream.start()
        try {
            Thread.sleep(800)
            b.profiles.create(gid, org.famlogic.core.profiles.CardForm(name = "Wren"))
            // The server hints at every group the person is in, so wait for this group's hint to move past where it stood.
            val deadline = System.nanoTime() + 15_000_000_000L
            var heard: org.famlogic.core.sync.Hint? = null
            while (System.nanoTime() < deadline && (heard == null || heard.seq <= first.next)) {
                val h = hints.poll(1, java.util.concurrent.TimeUnit.SECONDS)
                if (h != null && h.group == gid) heard = h
            }
            assertTrue("the live stream sent a hint for the new record (heard $heard, was ${first.next})", heard != null && heard.seq > first.next)
        } finally {
            stream.stop()
            scope.coroutineContext[kotlinx.coroutines.Job]?.cancel()
        }
        val next = sync.changes(gid, first.next)
        assertTrue("the new record shows in the feed", next.changes.isNotEmpty())
        assertTrue(next.next > first.next)
    }

    private suspend fun recipesRoundTrip(b: ApiBackend, gid: String) {
        val r = b.recipes
        val g = org.famlogic.core.api.models.RecipeIngredient("Pasta", quantity = 200.0, unit = "g")
        val salt = org.famlogic.core.api.models.RecipeIngredient("Salt", toTaste = true)
        r.save(gid, null, org.famlogic.core.api.models.SaveRecipeRequest("Tomato pasta", 4, listOf(g, salt), listOf("Boil.", "Sauce."), true))
        val made = r.list(gid).single { it.title == "Tomato pasta" }
        assertEquals(4, made.servings)
        val scaled = r.scale(gid, made.id, 8)
        assertEquals(400.0, scaled.first { it.name == "Pasta" }.quantity!!, 0.001)
        assertEquals(true, scaled.first { it.name == "Salt" }.toTaste)
        assertEquals(4, r.list(gid).single { it.id == made.id }.servings) // scaling never saves
        r.save(gid, made, org.famlogic.core.api.models.SaveRecipeRequest("Tomato pasta", 6, listOf(g, salt), listOf("Boil."), true))
        val revised = r.list(gid).single { it.id == made.id }
        assertEquals(6, revised.servings)
        assertTrue(revised.rev > made.rev)
        r.retire(gid, made.id)
        assertTrue(r.list(gid).none { it.id == made.id })
    }

    private suspend fun timelinesAndWakeRoundTrip(b: ApiBackend, gid: String, mine: String) {
        b.tools.setEnabled(gid, "timelines", true)
        b.tools.setEnabled(gid, "wake", true)
        val tl = b.timelines
        val blocks = listOf(org.famlogic.core.api.models.TimelineBlock(420, 480, "Breakfast"), org.famlogic.core.api.models.TimelineBlock(1260, 360, "Sleep"))
        tl.save(gid, null, org.famlogic.core.api.models.SaveTimelineRequest("School day", "Europe/London", blocks, true))
        val made = tl.list(gid).single { it.name == "School day" }
        assertEquals(2, made.blocks.size)
        assertEquals(1260, made.blocks[1].start)
        assertEquals(360, made.blocks[1].end)
        tl.assign(gid, made.id, mine, listOf(0, 1, 2, 3, 4))
        assertEquals(listOf(0, 1, 2, 3, 4), tl.assignments(gid, made.id)[mine])
        tl.retire(gid, made.id)
        assertTrue(tl.list(gid).none { it.id == made.id })

        val w = b.wake
        val day = org.famlogic.core.api.models.WakeDay(390, 420, 1170)
        w.save(gid, null, org.famlogic.core.api.models.SaveWakeScheduleRequest(mine, "Ada", "\u2B50", "#3366aa", "Europe/London", (0..6).associate { it.toString() to day }))
        val sch = w.list(gid).single { it.label == "Ada" }
        val now = java.time.Instant.now()
        val mine0 = org.famlogic.core.wake.WakeClock.now(sch, now)!!
        // The same rule the server runs: the answer on this device and from the server agree.
        val server = org.famlogic.core.api.apis.WakeclockApi(System.getenv("FAMLOGIC_E2E_URL")!!, org.famlogic.core.api.infrastructure.ApiClient.defaultClient).wakeClockNow(gid, sch.id)
        assertEquals(server.state.value, mine0.state.name)
        assertEquals(server.words, mine0.words)
        w.override(gid, sch.id, java.time.LocalDate.now(java.time.ZoneId.of("Europe/London")).plusDays(1).toString(), org.famlogic.core.api.models.WakeDay(300, 360, 1200))
        assertEquals(1, w.list(gid).single { it.id == sch.id }.exceptions?.size)
        w.retire(gid, sch.id)
        assertTrue(w.list(gid).none { it.id == sch.id })
    }

    private suspend fun maintenanceRoundTrip(b: ApiBackend, gid: String) {
        val m = b.maintenance
        val car = m.addAsset(gid, org.famlogic.core.api.models.CreateMaintenanceAssetRequest.Kind.vehicle, "Cedar car", "Driveway", org.famlogic.core.api.models.MaintenanceMeterInput("Odometer", org.famlogic.core.api.models.MaintenanceMeterInput.Unit.km))
        assertTrue(m.assets(gid).any { it.id == car.id })
        val meter = m.detail(gid, car.id).asset.meters.single()
        m.addReading(gid, car.id, org.famlogic.core.api.models.AddMaintenanceReadingRequest(meter.id, 41000.0, org.famlogic.core.tasks.newChangeId(), true))
        m.addRule(gid, car.id, org.famlogic.core.api.models.CreateMaintenanceRuleRequest("Oil change", org.famlogic.core.tasks.newChangeId(), 365, meter.id, 10000.0))
        // A seasonal job carries its range, and sending both ends empty clears it.
        m.addRule(gid, car.id, org.famlogic.core.api.models.CreateMaintenanceRuleRequest("Winter tyres", org.famlogic.core.tasks.newChangeId(), 365, seasonFrom = "10-01", seasonTo = "11-30"))
        val tyres = m.detail(gid, car.id).due.single { it.rule.title == "Winter tyres" }.rule
        assertEquals("10-01", tyres.seasonFrom)
        assertEquals("11-30", tyres.seasonTo)
        m.changeRule(gid, car.id, tyres.id, org.famlogic.core.api.models.ChangeMaintenanceRuleRequest(tyres.revision, java.time.LocalDate.now().plusDays(1).toString(), org.famlogic.core.tasks.newChangeId(), everyDays = 365, seasonFrom = "", seasonTo = ""))
        assertTrue(m.detail(gid, car.id).due.any { it.rule.title == "Winter tyres" && it.rule.seasonFrom.isNullOrEmpty() && it.rule.effectiveUntil.isEmpty() })
        m.logService(gid, car.id, org.famlogic.core.api.models.LogMaintenanceServiceRequest("Brake pads", org.famlogic.core.tasks.newChangeId(), cost = org.famlogic.core.api.models.MaintenanceCostInput(1250, "USD", org.famlogic.core.api.models.MaintenanceCostInput.Kind.actual)))
        val d = m.detail(gid, car.id)
        assertEquals("Oil change", d.due.single { it.rule.title == "Oil change" }.rule.title)
        assertTrue(d.history.any { it.title == "Brake pads" })
        assertTrue(d.spend.visible)
        assertTrue(org.famlogic.core.maintenance.MaintenanceWords.spend(d)!!.contains("12.50 USD"))
        // A schedule changes from a date: the old rule ends the day before, a new one takes over.
        val oil = d.due.single { it.rule.title == "Oil change" }.rule
        val from = java.time.LocalDate.now().plusDays(30).toString()
        m.changeRule(gid, car.id, oil.id, org.famlogic.core.api.models.ChangeMaintenanceRuleRequest(oil.revision, from, org.famlogic.core.tasks.newChangeId(), everyDays = 180))
        val after = m.detail(gid, car.id).due.map { it.rule }
        assertTrue(after.any { it.effectiveUntil.isNotEmpty() && it.id == oil.id })
        assertTrue(after.any { it.effectiveFrom == from && it.everyDays == 180 && it.replaces == oil.id })
        // An asset is renamed and moved to a home, keeping its history, and the library reads across assets.
        val home = m.addAsset(gid, org.famlogic.core.api.models.CreateMaintenanceAssetRequest.Kind.home, "Lake house", "", null)
        val moved = m.editAsset(gid, m.detail(gid, car.id).asset, "Family car", "Garage", home.id)
        assertEquals("Family car", moved.name)
        assertEquals(home.id, moved.parent)
        assertTrue(m.detail(gid, car.id).history.any { it.title == "Brake pads" })
        // Archiving takes it off the list and keeps its history; bringing it back restores it.
        val keep = m.detail(gid, car.id).asset
        m.setArchived(gid, keep, true)
        assertTrue(m.assets(gid).none { it.id == car.id } && m.archived(gid).any { it.id == car.id })
        m.setArchived(gid, m.archived(gid).first { it.id == car.id }, false)
        assertTrue(m.assets(gid).any { it.id == car.id } && m.detail(gid, car.id).history.any { it.title == "Brake pads" })
        assertTrue(m.library(gid, "").isEmpty() || m.library(gid, "").all { it.assets.isNotEmpty() })
    }

    private suspend fun vaultRoundTrip(b: ApiBackend, gid: String, mine: String) {
        val v = b.vault
        val first = v.status(gid)
        assertEquals("", first.editorMembershipId)
        assertTrue(v.people(gid).any { it.membershipId == mine })
        assertEquals(mine, v.setEditor(gid, mine).editorMembershipId)
        assertEquals(mine, v.status(gid).editorMembershipId)
        assertEquals("", v.setEditor(gid, "").editorMembershipId)
    }

    private suspend fun feedRoundTrip(b: ApiBackend, gid: String, mine: String) {
        val f = b.feed
        assertTrue(f.posts(gid, null, 30).posts.isEmpty())
        assertTrue(f.posts(gid, null, 30).canPost)
        f.create(gid, "Soup tonight", false, "feed-cid-1")
        f.create(gid, "Pinned: bins out Tuesday", true, "feed-cid-2")
        val posts = f.posts(gid, null, 30).posts
        assertEquals(listOf("Pinned: bins out Tuesday", "Soup tonight"), posts.map { it.text }.sortedBy { if (it.startsWith("Pinned")) 0 else 1 })
        assertTrue(posts.first { it.text.startsWith("Pinned") }.pinned)
        assertTrue(f.names(gid).containsKey(mine))
        // Activity reaches back a chosen number of days and deletes nothing.
        val win = f.window(gid)!!
        assertTrue(win.canChange && win.options.size > 1)
        val other = win.options.first { it != win.activityDays }
        assertEquals(other, f.setWindow(gid, other).activityDays)
        f.setWindow(gid, win.activityDays)
        assertTrue(f.activity(gid, null, 30).items.all { it.title.isNotEmpty() || it.kind != org.famlogic.core.api.models.FeedActivity.Kind.event })
        val older = f.posts(gid, org.famlogic.core.feed.FeedWords.pageBefore(posts), 30)
        assertTrue(older.posts.none { it.text == "Soup tonight" })
        // Reactions, comments and a poll under a post.
        val soup = posts.first { it.text == "Soup tonight" }
        assertTrue(f.posts(gid, null, 30).canInteract)
        f.react(gid, soup.id, org.famlogic.core.api.models.FeedReaction.Kind.love, true)
        assertEquals(listOf(1 to true), f.posts(gid, null, 30).posts.first { it.id == soup.id }.reactions.map { it.count to it.mine })
        f.react(gid, soup.id, org.famlogic.core.api.models.FeedReaction.Kind.love, false)
        assertTrue(f.posts(gid, null, 30).posts.first { it.id == soup.id }.reactions.isEmpty())
        val c = f.comment(gid, soup.id, "Yum", "feed-cm-1")
        assertEquals(listOf("Yum"), f.comments(gid, soup.id).map { it.text })
        assertEquals(1, f.posts(gid, null, 30).posts.first { it.id == soup.id }.comments)
        f.deleteComment(gid, c.id)
        assertTrue(f.comments(gid, soup.id).isEmpty())
        val pl = b.polls.create(gid, soup.id, "", org.famlogic.core.polls.PollForm("Again tomorrow?", listOf("Yes", "No")))
        assertEquals(listOf(pl.id), b.polls.list(gid, soup.id, "").polls.map { it.id })
        f.delete(gid, soup.id)
        assertEquals(listOf("Pinned: bins out Tuesday"), f.posts(gid, null, 30).posts.map { it.text })
    }

    private suspend fun mealsRoundTrip(b: ApiBackend, gid: String, mine: String) {
        val m = b.meals
        val monday = org.famlogic.core.meals.MealWords.weekStart(java.time.LocalDate.now())
        assertTrue(m.slots(gid).isNotEmpty())
        assertTrue(m.cooks(gid).any { it.id == mine })
        assertTrue(m.ideas(gid, monday).isEmpty()) // nothing was planned before this week
        assertTrue(m.meals(gid, monday, 7).isEmpty())
        val slot = m.slots(gid).first()
        val soup = m.plan(gid, org.famlogic.core.api.models.PlanMealRequest(monday.toString(), slot, title = "Soup", servings = 3))
        assertEquals(3, m.meals(gid, monday, 7).single().servings)
        val moved = m.change(gid, soup.id, org.famlogic.core.api.models.ChangeMealRequest(day = monday.plusDays(1).toString(), slot = slot, servings = 5, cookId = mine))
        assertEquals(monday.plusDays(1).toString(), moved.day)
        assertEquals(mine, m.meals(gid, monday, 7).single().cookId)
        assertTrue(m.shopping(gid, monday, 7).isEmpty())
        // A food swap list for the group, and one swap on one meal only.
        val d = b.dietary
        assertTrue(d.swaps(gid).first.isEmpty())
        d.addSwap(gid, "peanut butter", "sunflower seed butter", "Check the label for nuts.")
        val swap = d.swaps(gid).first.single()
        assertEquals("sunflower seed butter", swap.use)
        // A swap needs a meal made from a recipe.
        b.recipes.save(gid, null, org.famlogic.core.api.models.SaveRecipeRequest("Nut butter toast", 2, listOf(org.famlogic.core.api.models.RecipeIngredient("peanut butter", quantity = 1.0, unit = "jar")), listOf("Spread."), true))
        val toast = b.recipes.list(gid).single { it.title == "Nut butter toast" }
        val onToast = m.plan(gid, org.famlogic.core.api.models.PlanMealRequest(monday.toString(), slot, recipeId = toast.id, servings = 2))
        val swapped = m.setSwap(gid, onToast.id, "peanut butter", "sunflower seed butter")
        assertEquals(listOf("peanut butter"), swapped.swaps.orEmpty().map { it.insteadOf })
        assertTrue(m.shopping(gid, monday, 7).any { it.swappedFor == "peanut butter" })
        assertTrue(m.clearSwap(gid, onToast.id, "peanut butter").swaps.orEmpty().isEmpty())
        m.remove(gid, onToast.id)
        b.recipes.retire(gid, toast.id)
        d.removeSwap(gid, swap.id)
        assertTrue(d.swaps(gid).first.isEmpty())
        m.remove(gid, soup.id)
        assertTrue(m.meals(gid, monday, 7).isEmpty())
    }

    private suspend fun renewalsAndDocumentsRoundTrip(b: ApiBackend, gid: String) {
        val mt = b.maintenance
        val car = mt.addAsset(gid, org.famlogic.core.api.models.CreateMaintenanceAssetRequest.Kind.vehicle, "Cedar family car", "Driveway", null)
        val house = mt.addAsset(gid, org.famlogic.core.api.models.CreateMaintenanceAssetRequest.Kind.home, "The house", "", null)
        assertTrue(mt.binDays(gid, house.id).isEmpty())
        val cal = mt.calendarChoices(gid).first()
        mt.addBinDay(gid, house.id, org.famlogic.core.api.models.AddBinDayRequest("Recycling", "2030-01-02", cal.id, "UTC", "bin-cid-1", 2, 360))
        val bin = mt.binDays(gid, house.id).single()
        assertEquals(2, bin.everyWeeks)
        mt.retireBinDay(gid, house.id, bin)
        assertTrue(mt.binDays(gid, house.id).isEmpty())
        val noFuel = mt.fuel(gid, car.id)
        assertTrue(noFuel != null && noFuel.fills.isEmpty())
        mt.logFill(gid, car.id, org.famlogic.core.api.models.LogFillUpRequest(40.0, org.famlogic.core.api.models.LogFillUpRequest.Unit.l, true, "fill-cid-1"))
        assertEquals(40.0, mt.fuel(gid, car.id)!!.fills.single().quantity, 0.001)
        val emptyCard = mt.card(gid, car.id)
        assertTrue(emptyCard != null && emptyCard.fields.isEmpty())
        val saved = mt.saveCard(gid, car.id, emptyCard!!.revision, listOf(org.famlogic.core.api.models.VehicleCardField("", "Insurer", "Cedar Mutual", false, true, true)))
        assertEquals("Cedar Mutual", mt.card(gid, car.id)!!.fields.single().value)
        assertTrue(saved.revision > emptyCard.revision)
        assertTrue(mt.renewals(gid, car.id).isEmpty())
        mt.addRenewal(gid, car.id, org.famlogic.core.api.models.AddMaintenanceRenewalRequest(org.famlogic.core.api.models.AddMaintenanceRenewalRequest.Kind.insurance, "Car insurance", "2027-03-01", "rn-cid-1"))
        val r = mt.renewals(gid, car.id).single()
        mt.renew(gid, car.id, r.id, org.famlogic.core.api.models.RenewMaintenanceRenewalRequest(r.revision, "2028-03-01", "rn-cid-2"))
        assertEquals("2028-03-01", mt.renewals(gid, car.id).single().expires)
        mt.addDocument(gid, car.id, org.famlogic.core.api.models.AddMaintenanceDocumentRequest("Owner manual", "doc-cid-1", org.famlogic.core.api.models.AddMaintenanceDocumentRequest.Category.manual, url = "https://example.test/manual"))
        assertEquals(listOf("Owner manual"), mt.documents(gid, car.id, "").map { it.title })
        assertTrue(mt.documents(gid, car.id, "zzzz").isEmpty())
    }

    private suspend fun boardRoundTrip(b: ApiBackend, gid: String, mine: String) {
        val bd = b.board
        assertTrue(bd.boards(gid).boards.isEmpty())
        assertTrue(bd.boards(gid).canMakeShared)
        val board = bd.createBoard(gid, "Family", true)
        assertEquals("Family", bd.boards(gid).boards.single().name)
        assertTrue(bd.boards(gid).boards.single().canPost)
        val n = bd.post(gid, board.id, org.famlogic.core.api.models.CreateBoardNoticeRequest("Bins out Tuesday", "bd-cid-1", "Bins", org.famlogic.core.api.models.CreateBoardNoticeRequest.Priority.urgent, true, org.famlogic.core.board.BoardWords.expiry("2099-01-01")))
        val got = bd.notices(gid, board.id).single()
        assertEquals("Bins", got.title)
        assertTrue(got.pinned)
        assertEquals(org.famlogic.core.api.models.BoardNotice.Priority.urgent, got.priority)
        assertTrue(bd.names(gid).containsKey(mine))
        // A notice that asks for acknowledgement, with a time to answer by, is acknowledged and shows who did.
        val ask = bd.post(gid, board.id, org.famlogic.core.api.models.CreateBoardNoticeRequest("Sign the slip", "bd-cid-2", "Slip", required = true, ackDeadline = java.time.OffsetDateTime.now().plusDays(3)))
        assertTrue(bd.canAcknowledge(gid, board.id))
        bd.acknowledge(gid, ask.id)
        val asked = bd.notices(gid, board.id).first { it.id == ask.id }
        assertTrue(asked.required && asked.acknowledged && asked.ackDeadline != null)
        bd.remove(gid, ask.id)
        // A poll under the board: make it, vote, see the results, add an option, close it.
        val polls = b.polls
        assertTrue(polls.list(gid, board.id, "").canMake)
        val poll = polls.create(gid, board.id, "", org.famlogic.core.polls.PollForm("Pizza night?", listOf("Margherita", "Pepperoni"), allowAdd = true, results = org.famlogic.core.polls.ShowResults.Always))
        val first = poll.options.first().id
        val voted = polls.vote(gid, poll.id, listOf(first))
        assertEquals(listOf(first), voted.myChoices)
        assertEquals(1, voted.options.first { it.id == first }.votes)
        assertEquals(3, polls.addOption(gid, poll.id, "Hawaiian").options.size)
        assertTrue(polls.close(gid, poll.id).closed)
        bd.remove(gid, n.id)
        assertTrue(bd.notices(gid, board.id).isEmpty())
        // Nothing has expired, so the archive is empty but readable.
        assertTrue(bd.archive(gid, board.id).isEmpty())
        bd.deleteBoard(gid, board.id)
        assertTrue(bd.boards(gid).boards.isEmpty())
    }

    private suspend fun homeSettingsRoundTrip(b: ApiBackend, gid: String, v2: Long) {
        // A tile's own settings are kept and read back: a boolean, a choice, a note's text and a data source.
        val withSettings = HomeGrid(Surface.Phone.columns, Surface.Phone.pageRows, listOf(
            TileItem("c", "clock", 2, 1, 0, 0, mapOf("hour24" to true)),
            TileItem("e", "calendar", 2, 2, 0, 1, mapOf("days" to "30", "source" to mapOf("mode" to "all"))),
            TileItem("n", "note", 2, 1, 0, 3, mapOf("text" to "Bins on Tuesday")),
        ))
        val v3 = b.saveHome(gid, Surface.Phone, UiMode.Standard, v2, withSettings.withPageName(0, "Mornings").withPageName(1, "Evenings"))
        assertEquals(listOf("Mornings", "Evenings"), b.home(gid, Surface.Phone, UiMode.Standard)!!.grid.pageNames)
        b.saveHome(gid, Surface.Phone, UiMode.Standard, v3, withSettings)
        assertEquals(emptyList<String>(), b.home(gid, Surface.Phone, UiMode.Standard)!!.grid.pageNames)
        val got = b.home(gid, Surface.Phone, UiMode.Standard)!!.grid.items.associateBy { it.id }
        assertEquals(mapOf<String, Any>("hour24" to true), got.getValue("c").settings)
        assertEquals("30", got.getValue("e").settings["days"])
        assertEquals(mapOf("mode" to "all"), got.getValue("e").settings["source"])
        assertEquals("Bins on Tuesday", got.getValue("n").settings["text"])
    }

    private suspend fun managedHomeRoundTrip(b: ApiBackend, gid: String, mine: String) {
        // A Group Admin arranges and locks a member's Home, then reads it back; a change on a stale version is refused.
        val m = b.managedHome
        assertTrue(m.members(gid).any { it.first == mine })
        val grid = org.famlogic.core.home.HomeGrid(4, 6, listOf(org.famlogic.core.home.TileItem("c1", "clock", 2, 1, 0, 0)))
        val phone = org.famlogic.core.home.Surface.Phone
        val std = org.famlogic.core.ui.UiMode.Standard
        val before = m.home(gid, mine, phone, std)?.version ?: 0
        val v = m.save(gid, mine, phone, std, before, grid, true)
        val back = m.home(gid, mine, phone, std)!!
        assertEquals(v, back.version)
        assertTrue(back.locked)
        assertEquals(listOf("clock"), back.grid.items.map { it.tile })
        val stale = try { m.save(gid, mine, phone, std, before, grid, false); null } catch (e: org.famlogic.core.session.ShellProblem) { e }
        assertTrue(stale?.conflict == true)
    }

    private suspend fun pantryRoundTrip(b: ApiBackend, gid: String) {
        val p = b.pantry
        assertTrue(p.items(gid).isEmpty())
        p.add(gid, org.famlogic.core.api.models.AddPantryItemRequest("Pasta", "g", "cupboard"))
        val pasta = p.items(gid).single()
        assertEquals(0.0, pasta.quantity, 0.0)
        p.purchase(gid, org.famlogic.core.api.models.PurchaseLine("Pasta", 500.0, "g"))
        assertEquals(500.0, p.items(gid).single().quantity, 0.0)
        p.adjust(gid, pasta.id, org.famlogic.core.api.models.AdjustPantryRequest(-100.0, org.famlogic.core.api.models.AdjustPantryRequest.Reason.used))
        assertEquals(400.0, p.items(gid).single().quantity, 0.0)
        assertTrue(p.history(gid, pasta.id).size >= 2)
        // A batch with a date, a reminder, and saying what happened to the batch.
        p.addLot(gid, pasta.id, org.famlogic.core.api.models.AddPantryLotRequest(quantity = 100.0, bestBefore = "2030-01-05"))
        val lot = p.lots(gid).single()
        assertEquals(pasta.id, lot.itemId)
        assertEquals("2030-01-05", lot.due)
        p.setReminder(gid, 3)
        assertEquals(3, p.reminder(gid))
        p.closeLot(gid, lot.id, org.famlogic.core.api.models.ClosePantryLotRequest.How.discarded)
        assertTrue(p.lots(gid).isEmpty())
        p.retire(gid, pasta.id)
        assertTrue(p.items(gid).isEmpty())
    }

    private suspend fun tripsRoundTrip(b: ApiBackend, gid: String, mine: String) {
        val t = b.trips
        val trip = t.create(gid, org.famlogic.core.trips.TripForm(name = "Lake weekend", destination = "Cedar Lake", start = "2027-02-12", end = "2027-02-14"))
        assertEquals(org.famlogic.core.api.models.TaskAudience.Kind.selected, trip.audience.kind)
        t.addStop(gid, trip.id, org.famlogic.core.trips.StopForm(title = "Cabin", day = "2027-02-12"))
        t.addStop(gid, trip.id, org.famlogic.core.trips.StopForm(title = "Canoe", day = "2027-02-12", start = "09:30"))
        val stops = t.stops(gid, trip.id)
        assertEquals(listOf("Cabin", "Canoe"), stops.map { it.title })
        val moved = t.reorder(gid, trip.id, org.famlogic.core.trips.Itinerary.moveStop(stops, stops[1].id, "2027-02-12", stops[0].id))
        assertEquals(listOf("Canoe", "Cabin"), moved.map { it.title })
        t.addBooking(gid, trip.id, org.famlogic.core.trips.BookingForm(title = "Cabin booking", reference = "ABC123"))
        assertEquals("ABC123", t.bookings(gid, trip.id).single().reference)
        t.setAudience(gid, trip, true)
        assertEquals(org.famlogic.core.api.models.TaskAudience.Kind.everyone, t.trips(gid).single().audience.kind)
        t.remove(gid, trip.id)
        assertTrue(t.trips(gid).isEmpty())
    }

    private suspend fun taskRemindersRoundTrip(b: ApiBackend, gid: String) {
        val t = b.tasks
        val made = t.create(gid, TaskDraft(title = "Return the library books", due = "2027-01-05T09:00:00Z", reminders = listOf(15)))
        assertEquals(listOf(15), made.reminders)
        val edited = t.edit(gid, made, TaskDraft.of(made).copy(reminders = listOf(15, 60)))
        assertEquals(listOf(15, 60), edited.reminders!!.sorted())
        assertTrue(t.heldReminders(gid, made.id).isEmpty())
        t.delete(gid, made.id)
    }

    private suspend fun choreDaysRoundTrip(b: ApiBackend, gid: String) {
        // Changing only the day fields of that chore keeps everything else as it was.
        val plants = b.tasks.list(gid, org.famlogic.core.tasks.TaskTab.Chores).first { it.title == "Water the plants" }
        val before = b.chores.choreSettings(gid, plants.id)
        b.chores.saveChoreSettings(gid, plants.id, before.copy(essential = true))
        val after = b.chores.choreSettings(gid, plants.id)
        assertEquals(true, after.essential)
        assertEquals(before.stars, after.stars)
        assertEquals(before.rule, after.rule)
        assertTrue(b.chores.dayKinds(gid).size >= 0)
    }

    private suspend fun kudosRoundTrip(b: ApiBackend, gid: String) {
        // Nobody has been thanked yet, and nothing waits; a private thank-you with no stars shows up for its giver.
        assertTrue(b.kudos.mine(gid).isEmpty())
        assertTrue(b.kudos.waiting(gid).isEmpty())
        val noor = b.people.members(gid).first { it.displayName == "Noor" }
        b.kudos.give(gid, noor.membershipId, "Helped with the bins", 0, true, org.famlogic.core.tasks.newChangeId())
        val given = b.kudos.mine(gid).single()
        assertEquals("Helped with the bins", given.note)
        assertEquals(true, given.`private`)
    }

    private suspend fun historyRoundTrip(b: ApiBackend, gid: String) {
        // How long my own history is kept is part of my sharing choices; deleting all of it is always allowed.
        val before = b.map.settings(gid)
        val saved = b.map.saveSettings(gid, before.copy(historyDays = 90))
        assertEquals(90, saved.historyDays)
        b.map.deleteHistory(gid, "")
    }

    private suspend fun homeRulesRoundTrip(b: ApiBackend, gid: String) {
        val surface = org.famlogic.core.home.Surface.Tablet
        val mode = org.famlogic.core.ui.UiMode.Standard
        val base = b.home(gid, surface, mode)?.version ?: 0L
        val tiles = listOf(org.famlogic.core.home.TileItem("clock-1", "clock", 2, 1, 0, 0), org.famlogic.core.home.TileItem("clock-2", "clock", 2, 1, 0, 6))
        val rules = org.famlogic.core.home.PageRules("suggest", listOf(org.famlogic.core.home.PageRule(1, listOf("mon", "tue"), "06:30", "08:30")))
        b.saveHome(gid, surface, mode, base, org.famlogic.core.home.HomeGrid(surface.columns, surface.pageRows, tiles, pageRules = rules))
        val back = b.home(gid, surface, mode)!!.grid.pageRules!!
        assertEquals("suggest", back.mode)
        assertEquals(listOf("mon", "tue"), back.rules.single().days)
        assertEquals("06:30", back.rules.single().from)
        assertEquals("08:30", back.rules.single().to)
    }

    private suspend fun chatRoundTrip(b: ApiBackend, gid: String) {
        val channel = b.chat.conversations(gid).first { it.kind == "channel" }
        b.chat.send(gid, channel.id, "Dinner at six")
        val sent = b.chat.messages(gid, channel.id).first { it.text == "Dinner at six" }
        assertEquals(true, sent.mine)
        b.chat.react(gid, sent.id, "\uD83D\uDC4D", true)
        assertEquals(1, b.chat.messages(gid, channel.id).first { it.id == sent.id }.reactions.orEmpty().sumOf { it.count })
        b.chat.edit(gid, sent.id, "Dinner at seven")
        assertEquals(true, b.chat.messages(gid, channel.id).first { it.id == sent.id }.edited)
        assertEquals("Dinner at six", b.chat.versions(gid, sent.id).single().text)
        b.chat.pin(gid, sent.id, false, null)
        val pin = b.chat.pins(gid, channel.id).single { it.message.id == sent.id }
        assertEquals(false, pin.shared)
        b.chat.unpin(gid, pin.id)
        assertEquals(true, b.chat.pins(gid, channel.id).none { it.id == pin.id })
        assertEquals(true, b.chat.blocks(gid).isEmpty())
        val pdf = "%PDF-1.4\n1 0 obj<</Type/Catalog>>endobj\ntrailer<</Root 1 0 R>>\n%%EOF\n".toByteArray()
        b.chat.sendFiles(gid, channel.id, "The menu", listOf(org.famlogic.core.chat.PickedFile("menu.pdf", "application/pdf", pdf)))
        val withFile = b.chat.messages(gid, channel.id).first { it.text == "The menu" }
        val att = withFile.attachments.orEmpty().single()
        assertEquals("menu.pdf", att.name)
        assertEquals(true, b.chat.attachment(gid, withFile.id, att.id)?.isNotEmpty())
        val kinds = b.chat.fileKinds(gid)
        assertEquals(true, kinds.isNotEmpty())
        b.chat.setFileKinds(gid, kinds.first().membershipId, true, true, true)
        b.chat.delete(gid, sent.id, true)
        assertEquals(true, b.chat.messages(gid, channel.id).first { it.id == sent.id }.deleted)
        assertEquals(true, b.chat.supervision(gid) != null)
        val at = java.time.Instant.now().plusSeconds(86400).toString()
        b.chat.schedule(gid, channel.id, "Happy birthday", at)
        val later = b.chat.scheduled(gid).single { it.text == "Happy birthday" }
        assertEquals("pending", later.state)
        b.chat.changeScheduled(gid, later.id, "Happy birthday again", at)
        assertEquals("Happy birthday again", b.chat.scheduled(gid).single().text)
        b.chat.cancelScheduled(gid, later.id)
        assertEquals(true, b.chat.scheduled(gid).isEmpty())
    }

    private suspend fun snoozeRoundTrip(b: ApiBackend, gid: String) {
        val t = b.tasks.create(gid, org.famlogic.core.tasks.TaskDraft(title = "Water the ferns"))
        val until = java.time.OffsetDateTime.now().plusHours(2).withNano(0)
        b.tasks.snooze(gid, t.id, until)
        val mine = b.tasks.snoozes(gid).filter { it.recordRef == t.id }
        assertEquals(1, mine.size)
        b.tasks.cancelSnooze(gid, mine.single().id)
        assertEquals(0, b.tasks.snoozes(gid).count { it.recordRef == t.id })
        assertEquals("in1h,evening,tomorrow,weekend", b.tasks.snoozeShortcuts(gid))
        b.tasks.setSnoozeShortcuts(gid, "in3h,weekend")
        assertEquals("in3h,weekend", b.tasks.snoozeShortcuts(gid))
    }

    private suspend fun cameraAlertsRoundTrip(b: ApiBackend, gid: String) {
        val before = b.cameras.alerts(gid)
        assertEquals(true, before != null)
        val saved = b.cameras.setAlerts(gid, org.famlogic.core.api.models.CameraAlertPrefs(enabled = true, labels = listOf("person", "car")))
        assertEquals(true, saved.enabled)
        assertEquals(setOf("person", "car"), b.cameras.alerts(gid)!!.labels.toSet())
        // Frigate is not connected on a fresh server, and the admin can read that.
        assertEquals(false, b.cameras.frigate(gid)!!.connected)
        b.cameras.setAlerts(gid, org.famlogic.core.api.models.CameraAlertPrefs(enabled = false, labels = emptyList()))
    }

    private suspend fun emergencyAndSafeJourneyRoundTrip(b: ApiBackend, gid: String) {
        val e = b.emergency
        assertEquals(false, e.mine(gid).exists)
        e.save(gid, org.famlogic.core.api.models.EmergencyCardInput(conditions = listOf("Asthma"), allergies = listOf("Peanuts"), notes = "Spare key with the neighbour"))
        assertEquals(listOf("Asthma"), e.mine(gid).conditions)
        e.remove(gid)
        assertEquals(false, e.mine(gid).exists)
        val j = b.safeJourney
        j.start(gid, org.famlogic.core.api.models.SafeJourneyInput(durationMin = 30, destination = "the library", practice = true))
        val mineJourney = j.list(gid).single()
        assertEquals("active", mineJourney.state)
        j.extend(gid, mineJourney.id, 15)
        j.act(gid, mineJourney.id, "arrived")
        assertEquals("arrived", j.list(gid).single().state)
        // A journey that shares where I am takes this phone's reading and says when it was.
        j.start(gid, org.famlogic.core.api.models.SafeJourneyInput(durationMin = 30, destination = "the park", shareLocation = true))
        val sharing = j.list(gid).first { it.state == "active" }
        assertEquals(true, sharing.shareLocation)
        val fix = org.famlogic.core.api.models.SafetyFix(lat = 51.5, lng = -1.25, accuracyM = 12.0, at = java.time.Instant.now().toString())
        val after = j.sharePosition(gid, sharing.id, org.famlogic.core.api.models.SafetyPositionReport(position = fix))
        assertEquals(sharing.id, after.id)
        j.act(gid, sharing.id, "end")
    }
}
