package org.famlogic.core.launcher

import com.squareup.moshi.Moshi
import com.squareup.moshi.kotlin.reflect.KotlinJsonAdapterFactory
import java.io.File
import java.time.Instant
import java.time.ZoneId
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** Runs the cases the server also runs (contracts/fixtures/launcher-access.json). */
class AccessRulesTest {
    private val moshi = Moshi.Builder().addLast(KotlinJsonAdapterFactory()).build()
    private val any = moshi.adapter(Any::class.java)

    @Suppress("UNCHECKED_CAST")
    private fun obj(v: Any?) = (v as? Map<String, Any?>) ?: emptyMap()

    @Suppress("UNCHECKED_CAST")
    private fun list(v: Any?) = (v as? List<Any?>) ?: emptyList()

    private inline fun <reified T> conv(v: Any?): T = moshi.adapter(T::class.java).fromJsonValue(v)!!

    private fun num(v: Any?) = (v as Number).toInt()

    @Test fun sharedCases() {
        val file = listOf("../../contracts/fixtures/launcher-access.json", "../contracts/fixtures/launcher-access.json", "contracts/fixtures/launcher-access.json")
            .map(::File).first { it.exists() }
        val root = obj(any.fromJson(file.readText()))
        val base = obj(root["base"])
        val cases = list(root["cases"]).map(::obj)
        assertTrue(cases.size >= 20)
        for (c in cases) {
            val title = c["title"] as String
            var policy: Policy = conv(base["policy"])
            c["policy"]?.let { over ->
                val o = obj(over)
                o["default"]?.let { policy = policy.copy(default = it as String) }
                o["apps"]?.let { policy = policy.copy(apps = list(it).map { a -> conv<AppRule>(a) }) }
                o["bedtime"]?.let { policy = policy.copy(bedtime = conv(it)) }
                o["school"]?.let { policy = policy.copy(school = conv(it)) }
                o["dailyMinutes"]?.let { policy = policy.copy(dailyMinutes = num(it)) }
                o["day"]?.let { policy = policy.copy(day = conv(it)) }
            }
            val facts: Facts = conv(obj(base["facts"]) + obj(c["facts"]))
            val zone = ZoneId.of((c["zone"] ?: base["zone"]) as String)
            val used = ((c["used"] ?: base["used"]) as? Map<*, *>).orEmpty().entries.associate { it.key as String to num(it.value) }
            val total = num(c["usedTotal"] ?: base["usedTotal"] ?: 0)
            val grants = list(c["grants"] ?: base["grants"]).map { conv<Grant>(it) }
            val inputs = Inputs(Instant.parse(c["at"] as String), zone, facts, used, total, grants)
            val expect = obj(c["expect"])
            val got = AccessRules.decide(policy, c["app"] as String, inputs)
            assertEquals(title, expect["allowed"] as Boolean, got.allowed)
            list(expect["codes"]).takeIf { it.isNotEmpty() }?.let { assertEquals(title, it.map { s -> s as String }.sorted(), got.reasons.map { r -> r.code }.sorted()) }
            list(expect["links"]).takeIf { it.isNotEmpty() }?.let { assertEquals(title, it.map { s -> s as String }, got.reasons.flatMap { r -> r.links }.map { l -> l.id }) }
            expect["remaining"]?.let { assertEquals(title, num(it), got.remainingMinutes) }
            expect["global"]?.let { g ->
                val gs = obj(g)
                val state = AccessRules.globalState(policy, inputs)
                gs["bedtime"]?.let { assertEquals(title, it as Boolean, state.bedtime) }
                gs["windDown"]?.let { assertEquals(title, it as Boolean, state.windDown) }
                gs["school"]?.let { assertEquals(title, it as Boolean, state.school) }
            }
        }
    }
}
