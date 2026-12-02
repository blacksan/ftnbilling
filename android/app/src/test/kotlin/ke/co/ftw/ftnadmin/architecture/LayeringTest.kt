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

    /** domain/ is plain Kotlin: no Android resources (R) and no Compose. */
    @Test fun domainUsesNeitherResourcesNorCompose() {
        val forbidden = Regex("""\b(${Regex.escape("$base.R")}\b|androidx\.compose\.)""")
        val bad = sources("domain").flatMap { f ->
            f.readLines().mapIndexedNotNull { i, line ->
                val code = line.trim()
                if (code.startsWith("//") || code.startsWith("*") || code.startsWith("/*")) return@mapIndexedNotNull null
                if (forbidden.containsMatchIn(code)) "${f.relativeTo(root)}:${i + 1}: $code" else null
            }
        }
        if (bad.isNotEmpty()) fail("domain/ must not use R or androidx.compose:\n" + bad.joinToString("\n"))
    }

    /** Every file's package line names its directory, so a move can never leave a file in the wrong package. */
    @Test fun packageLinesMatchDirectories() {
        val files = root.walkTopDown().filter { it.isFile && it.extension == "kt" }.toList()
        assertTrue(files.isNotEmpty())
        val bad = files.mapNotNull { f ->
            val dir = f.parentFile.relativeTo(root).path.replace(File.separatorChar, '.')
            val expected = if (dir.isEmpty()) base else "$base.$dir"
            val declared = f.useLines { lines -> lines.firstOrNull { it.startsWith("package ") }?.removePrefix("package ")?.trim() }
            if (declared != expected) "${f.relativeTo(root)}: package $declared, expected $expected" else null
        }
        if (bad.isNotEmpty()) fail("package lines that do not match the directory:\n" + bad.joinToString("\n"))
    }
}
