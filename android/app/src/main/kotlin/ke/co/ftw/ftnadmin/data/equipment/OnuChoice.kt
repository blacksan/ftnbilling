package ke.co.ftw.ftnadmin.data.equipment

import ke.co.ftw.ftnadmin.data.onu.RegisterItem

/**
 * The ONU chooser's search, the same rule as the server's (`GET /equipment?assignable=1&q=`): part of a serial (any of the ONU's
 * serials) or of the model, any case; or part of the WAN MAC, with or without separators (`7c:87`, `7c87`, `7C-87`).
 */
fun RegisterItem.matchesOnuQuery(query: String): Boolean {
    val q = query.trim()
    if (q.isEmpty()) return true
    if (listOf(serial, gponSerial, tr069Serial, mac, model).any { it.contains(q, ignoreCase = true) }) return true
    val bare = q.filterNot { it == ':' || it == '-' || it == '.' || it == ' ' }
    if (bare.isEmpty() || !bare.all { it.isDigit() || it.lowercaseChar() in 'a'..'f' }) return false
    return mac.filter { it.isLetterOrDigit() }.contains(bare, ignoreCase = true)
}

/** The ONUs of this list that match [query], in the list's order. */
fun List<RegisterItem>.matchingOnus(query: String): List<RegisterItem> = filter { it.matchesOnuQuery(query) }

/** One line under the serial: the WAN MAC and the model. */
val RegisterItem.onuSubtitle: String
    get() = listOf(mac, model).filter { it.isNotBlank() }.joinToString("  |  ")
