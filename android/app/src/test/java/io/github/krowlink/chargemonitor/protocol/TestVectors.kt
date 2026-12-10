package io.github.krowlink.chargemonitor.protocol

import java.io.File

/**
 * Access to the shared protocol test vectors in `testdata/protocol/`.
 *
 * The JVM unit tests run with the module directory `android/app` as the working directory, so the
 * vectors are found under `../../testdata/protocol/`. A few alternative locations are tried as
 * well so that the tests also work when they are started from another directory.
 */
object TestVectors {

    private const val RELATIVE_PATH = "../../testdata/protocol"

    private val CANDIDATE_DIRECTORIES = listOf(
        RELATIVE_PATH,
        "../testdata/protocol",
        "testdata/protocol",
        "$RELATIVE_PATH/../..",
    )

    /** Returns the directory that holds the shared test vectors. */
    fun directory(): File {
        val candidates = CANDIDATE_DIRECTORIES.map { File(it).absoluteFile }
        candidates.firstOrNull { File(it, "valid_packets.json").isFile }?.let { return it }
        throw IllegalStateException(
            "Shared test vectors not found; looked in " + candidates.joinToString(", ")
        )
    }

    /** Returns the file with the shared test vectors of the given name. */
    fun file(name: String): File = File(directory(), name)
}
