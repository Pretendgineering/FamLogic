package org.famlogic.feature.feed

import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.assertCountEquals
import androidx.compose.ui.test.onAllNodesWithContentDescription
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextReplacement
import java.time.LocalDate
import java.time.OffsetDateTime
import java.time.ZoneOffset
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.FeedPost
import org.famlogic.core.feed.FeedBackend
import org.famlogic.core.feed.FeedModel
import org.famlogic.core.feed.FeedWords
import org.famlogic.core.feed.NoFeedBackend
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

private fun post(id: String, who: String, text: String, at: String, pinned: Boolean = false) =
    FeedPost(id = id, revision = 1, author = who, text = text, pinned = pinned, posted = OffsetDateTime.parse(at), canRemove = true, comments = 0, reactions = emptyList())

class FakeFeed(var offline: Boolean = false, var canPost: Boolean = true, var canInteract: Boolean = true) : FeedBackend by NoFeedBackend {
    val all = mutableListOf(
        post("p1", "m-g1", "Soup tonight", "2026-12-22T10:00:00Z"),
        post("p2", "m-g2", "Dentist on Thursday", "2026-12-21T09:00:00Z"),
        post("p3", "m-g1", "Bins out Tuesday", "2026-12-10T09:00:00Z", pinned = true),
    )
    val log = mutableListOf<String>()
    override suspend fun posts(groupId: String, before: OffsetDateTime?, limit: Int): org.famlogic.core.feed.FeedPage {
        if (offline) throw ShellProblem("Cannot reach the server.", offline = true)
        val pinned = if (before == null) all.filter { it.pinned } else emptyList()
        val plain = all.filter { !it.pinned && (before == null || it.posted < before) }.sortedByDescending { it.posted }.take(limit)
        return org.famlogic.core.feed.FeedPage(pinned + plain, canPost, canInteract)
    }
    override suspend fun names(groupId: String) = mapOf("m-g1" to "Mira Cedar", "m-g2" to "Joss Cedar")
    override suspend fun create(groupId: String, text: String, pinned: Boolean, changeId: String) {
        log += "create $text pinned=$pinned"
        all += post("p9", "m-g1", text, "2026-12-22T11:00:00Z", pinned)
    }
    override suspend fun delete(groupId: String, postId: String) { log += "delete $postId"; all.removeAll { it.id == postId } }
    val comments = mutableListOf(org.famlogic.core.api.models.FeedComment("c1", "p1", "m-g2", "Yum", OffsetDateTime.parse("2026-12-22T10:30:00Z"), true))
    override suspend fun react(groupId: String, postId: String, kind: org.famlogic.core.api.models.FeedReaction.Kind, on: Boolean) { log += "react $postId ${kind.value} $on" }
    override suspend fun comments(groupId: String, postId: String) = comments.filter { it.postId == postId }
    override suspend fun comment(groupId: String, postId: String, text: String, changeId: String): org.famlogic.core.api.models.FeedComment {
        log += "comment $postId $text"
        return org.famlogic.core.api.models.FeedComment("c9", postId, "m-g1", text, OffsetDateTime.parse("2026-12-22T11:00:00Z"), true).also { comments += it }
    }
    override suspend fun deleteComment(groupId: String, commentId: String) { log += "uncomment $commentId"; comments.removeAll { it.id == commentId } }
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h2400dp-xxhdpi")
class FeedTest {
    @get:Rule val rule = createComposeRule()
    private val zone = ZoneOffset.UTC
    private val today = LocalDate.of(2026, 12, 22)
    private fun model(b: FeedBackend, page: Int = 30) =
        FeedModel({ b }, CoroutineScope(Dispatchers.Unconfined), page = page).also { it.open("g1") }

    @Test fun postsAreGroupedUnderDayHeadingsWithPinnedFirst() {
        val days = FeedWords.grouped(FakeFeed().all, zone, today)
        assertEquals(listOf("Pinned", "Today", "Yesterday"), days.map { it.heading })
    }

    @Test fun showsPostsWithNamesAndAnEmptyLine() {
        val m = model(FakeFeed())
        rule.setContent { FamTheme(UiPrefs()) { FeedScreen(m, {}, zone, { today }) } }
        rule.onNodeWithText("Family Feed").assertExists()
        rule.onNodeWithText("Pinned").assertExists()
        rule.onNodeWithText("Soup tonight").assertExists()
        rule.onNodeWithText("Joss Cedar", substring = true).assertExists()
    }

    @Test fun withoutPermissionThereIsNoPostForm() {
        val m = model(FakeFeed(canPost = false))
        rule.setContent { FamTheme(UiPrefs()) { FeedScreen(m, {}, zone, { today }) } }
        rule.onNodeWithText("Soup tonight").assertExists()
        rule.onNodeWithContentDescription("Write a post").assertDoesNotExist()
        rule.onNodeWithText("Post").assertDoesNotExist()
    }

    @Test fun anEmptyFeedSaysSo() {
        val m = model(FakeFeed().also { it.all.clear() })
        rule.setContent { FamTheme(UiPrefs()) { FeedScreen(m, {}, zone, { today }) } }
        rule.onNodeWithText("No posts yet").assertExists()
    }

    @Test fun postingSendsTheTextAndPin() {
        val b = FakeFeed()
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { FeedScreen(m, {}, zone, { today }) } }
        rule.onNodeWithContentDescription("Write a post").performTextReplacement("Pizza Friday")
        rule.onNodeWithText("Pin to the top").performClick()
        rule.onNodeWithText("Post").performClick()
        assertEquals(listOf("create Pizza Friday pinned=true"), b.log)
        rule.onNodeWithText("Pizza Friday").assertExists()
        assertEquals("", m.state.value.text)
    }

    @Test fun removingAPostDropsIt() {
        val b = FakeFeed()
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { FeedScreen(m, {}, zone, { today }) } }
        rule.onNodeWithContentDescription("Remove post by Joss Cedar").performClick()
        assertEquals(listOf("delete p2"), b.log)
        rule.onNodeWithText("Dentist on Thursday").assertDoesNotExist()
    }

    @Test fun olderPostsPageInWithoutRepeats() {
        val m = model(FakeFeed(), page = 1)
        assertTrue(m.state.value.more)
        m.older()
        assertEquals(listOf("p3", "p1", "p2"), m.state.value.posts.map { it.id })
        assertTrue(!m.state.value.more || m.state.value.posts.size == 3)
    }

    @Test fun offlineShowsTheErrorNotTheEmptyLine() {
        val m = model(FakeFeed(offline = true))
        rule.setContent { FamTheme(UiPrefs()) { FeedScreen(m, {}, zone, { today }) } }
        rule.onNodeWithText("Cannot reach the server.").assertExists()
        rule.onNodeWithText("No posts yet").assertDoesNotExist()
    }

    @Test fun reactionsAndCommentsAreOfferedOnlyToThoseWhoMayInteract() {
        val b = FakeFeed()
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { FeedScreen(m, {}, zone, { today }) } }
        rule.waitForIdle()
        rule.onAllNodesWithContentDescription("Like").assertCountEquals(3)
        val p1 = m.state.value.posts.first { it.id == "p1" }
        m.react(p1, org.famlogic.core.api.models.FeedReaction.Kind.like)
        assertEquals("react p1 like true", b.log.last())
        assertEquals(listOf(1 to true), m.state.value.posts.first { it.id == "p1" }.reactions.map { it.count to it.mine })
        m.react(m.state.value.posts.first { it.id == "p1" }, org.famlogic.core.api.models.FeedReaction.Kind.like)
        assertEquals("react p1 like false", b.log.last())
        assertEquals(emptyList<Any>(), m.state.value.posts.first { it.id == "p1" }.reactions)
        rule.onAllNodesWithText("Comment").assertCountEquals(3)

    }

    @Test fun noReactionOrCommentButtonsWithoutPermission() {
        val m = model(FakeFeed(canInteract = false))
        rule.setContent { FamTheme(UiPrefs()) { FeedScreen(m, {}, zone, { today }) } }
        rule.waitForIdle()
        rule.onAllNodesWithContentDescription("Like").assertCountEquals(0)
        rule.onAllNodesWithText("Comment").assertCountEquals(0)
    }

    @Test fun commentsLoadOnDemandAreAddedAndRemoved() {
        val b = FakeFeed()
        val m = model(b)
        val p1 = m.state.value.posts.first { it.id == "p1" }
        m.toggleComments(p1)
        assertEquals(listOf("Yum"), m.state.value.comments!!.map { it.text })
        m.typeComment("Thanks!")
        m.comment(p1)
        assertEquals("comment p1 Thanks!", b.log.last())
        assertEquals(1, m.state.value.posts.first { it.id == "p1" }.comments)
        assertEquals("", m.state.value.commentText)
        m.removeComment(p1, m.state.value.comments!!.first { it.id == "c1" })
        assertEquals(listOf("Thanks!"), m.state.value.comments!!.map { it.text })
        m.toggleComments(p1)
        assertEquals(null, m.state.value.comments)
    }

    @Test fun reactionCountsFollowTheWeb() {
        val k = org.famlogic.core.api.models.FeedReaction.Kind.like
        val a = FeedWords.withReaction(emptyList(), k, true)
        assertEquals(listOf(1 to true), a.map { it.count to it.mine })
        assertEquals(emptyList<Any>(), FeedWords.withReaction(a, k, false))
        assertEquals("Comment", FeedWords.commentsLabel(0))
        assertEquals("1 comment", FeedWords.commentsLabel(1))
        assertEquals("3 comments", FeedWords.commentsLabel(3))
    }
}
