package ke.co.ftw.ftnadmin.architecture

import java.io.File
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test

/**
 * Keeps the layers apart by reading the main source tree (Gradle runs unit tests in the module directory):
 * core/, data/ and domain/ never import the UI, and the design system (ui/designsystem) never imports data/ or domain/.
 * Imports and fully qualified references both count.
 */
class LayeringTest {
    private val root = File("src/main/kotlin/ke/co/ftw/ftnadmin")
    private val base = "ke.co.ftw.ftnadmin"

    private fun sources(dir: String): List<File> = File(root, dir).walkTopDown().filter { it.isFile && it.extension == "kt" }.toList()

    /** Lines of [f] (comments left out) that reference any of [packages], as "path:line: text". */
    private fun offences(f: File, packages: List<String>): List<String> {
        val pattern = Regex("""\b(${packages.joinToString("|") { Regex.escape("$base.$it") }})\.""")
        return f.readLines().mapIndexedNotNull { i, line ->
            val code = line.trim()
            if (code.startsWith("//") || code.startsWith("*") || code.startsWith("/*")) return@mapIndexedNotNull null
            if (pattern.containsMatchIn(code)) "${f.relativeTo(root)}:${i + 1}: $code" else null
        }
    }

    private fun check(dirs: List<String>, forbidden: List<String>) {
        val files = dirs.flatMap(::sources)
        assertTrue("no sources found under $root (is the working directory the module?)", files.isNotEmpty())
        val bad = files.flatMap { offences(it, forbidden) }
        if (bad.isNotEmpty()) fail("${dirs.joinToString()} must not use ${forbidden.joinToString()}:\n" + bad.joinToString("\n"))
    }

    @Test fun coreDataAndDomainDoNotImportTheUi() = check(listOf("core", "data", "domain"), listOf("ui"))

    @Test fun designSystemDoesNotImportDataOrDomain() = check(listOf("ui/designsystem"), listOf("data", "domain"))
}
