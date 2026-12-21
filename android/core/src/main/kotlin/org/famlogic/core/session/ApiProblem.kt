package org.famlogic.core.session

import com.squareup.moshi.Moshi
import com.squareup.moshi.kotlin.reflect.KotlinJsonAdapterFactory
import org.famlogic.core.api.infrastructure.ClientError
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.Error

/** The server answers a refusal with `{"error": "..."}`; this finds those words, or says something plain. */
object ApiProblem {
    private val adapter = Moshi.Builder().addLast(KotlinJsonAdapterFactory()).build().adapter(Error::class.java)

    fun message(e: ClientException): String {
        val body = when (val r = e.response) {
            is ClientError<*> -> r.body as? String
            else -> null
        }
        val words = body?.let { runCatching { adapter.fromJson(it)?.error }.getOrNull() }
        return words?.takeIf { it.isNotBlank() } ?: "Something went wrong."
    }
}
