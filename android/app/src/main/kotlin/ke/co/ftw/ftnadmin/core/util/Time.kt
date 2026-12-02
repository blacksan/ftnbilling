package ke.co.ftw.ftnadmin.core.util

import java.time.Instant

fun parseInstant(s: String?): Instant? = if (s.isNullOrBlank()) null else try {
    Instant.parse(s)
} catch (_: Exception) {
    try {
        java.time.OffsetDateTime.parse(s).toInstant()
    } catch (_: Exception) {
        null
    }
}
