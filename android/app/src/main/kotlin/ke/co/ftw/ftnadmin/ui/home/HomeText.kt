package ke.co.ftw.ftnadmin.ui.home

import java.util.Locale

/** Part of the day for the greeting, by the phone's local clock: morning before 12:00, afternoon before 17:00. */
enum class DayPart { Morning, Afternoon, Evening }

fun dayPart(hour: Int): DayPart = when {
    hour < 12 -> DayPart.Morning
    hour < 17 -> DayPart.Afternoon
    else -> DayPart.Evening
}

/**
 * The first name to greet: the first word of the sign-in name ("brian.k" -> "Brian", "Mary Wanjiru" -> "Mary"); a word
 * written all in lower case gets a capital, any other casing is kept. Blank when the name has no letters.
 */
fun firstName(username: String): String {
    val word = username.trim().split(' ', '.', '_', '-', '@').firstOrNull { w -> w.any { it.isLetter() } } ?: return ""
    return if (word == word.lowercase(Locale.ROOT)) word.replaceFirstChar { it.titlecase(Locale.ENGLISH) } else word
}

/** "▲ 3,500" / "▼ 1,500" / "0": the change from [before] to [now], with the arrow saying which way. */
fun deltaText(now: Long, before: Long): String {
    val d = now - before
    return when {
        d > 0 -> String.format(Locale.US, "▲ %,d", d)
        d < 0 -> String.format(Locale.US, "▼ %,d", -d)
        else -> "0"
    }
}
