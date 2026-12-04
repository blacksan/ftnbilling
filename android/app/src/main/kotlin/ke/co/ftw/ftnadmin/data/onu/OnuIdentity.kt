package ke.co.ftw.ftnadmin.data.onu

/**
 * The serial-first identity of an ONU, as the server reports it (read-only; the app never binds or changes it). An ONU is
 * known by its TR-069 serial, and its DeviceID is "OUI / ProductClass / Serial". The MAC is a physical, stock-take detail.
 * Every field is blank on an older server, which sends none of them.
 */
interface SerialIdentity {
    /** The serial the box is known by (the TR-069 serial). */
    val primarySerial: String

    /** "OUI / ProductClass / Serial". */
    val deviceId: String

    /** How far the box has got: discovered, authorised, contacted, linked, provisioned or confirmed. */
    val identState: String

    /** What the server's reconciler says about the serial: linked, authorised_not_contacted, contacted_not_linked, unknown, placement_mismatch or serial_mismatch. */
    val identClass: String
    val identClassTitle: String

    /** How the box was tied to its register item: exact (same serial) or owner (linked by hand). */
    val boundBy: String

    /** When it was tied, as the server sent it (RFC 3339); a register item that was never bound sends year 1. */
    val boundAt: String?
}

/** The reconciler found the serial cleanly identified (inventory, OLT and ACS agree). */
val SerialIdentity.isCleanlyLinked: Boolean get() = identClass == "linked"

/** "exact, 2026-12-03 10:21" - how and when the box was bound; empty when it never was. */
val SerialIdentity.boundSummary: String
    get() {
        if (boundBy.isBlank()) return ""
        val at = boundAt?.takeIf { it.isNotBlank() && !it.startsWith("0001") }?.take(16)?.replace('T', ' ')
        return if (at == null) boundBy else "$boundBy, $at"
    }
