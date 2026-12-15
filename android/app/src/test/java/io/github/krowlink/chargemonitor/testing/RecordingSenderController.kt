package io.github.krowlink.chargemonitor.testing

import io.github.krowlink.chargemonitor.service.SenderController

/**
 * A [SenderController] that only records the calls of the screen.
 *
 * It does not change the status of the sender, so that the tests can decide themselves what the
 * holder reports.
 */
class RecordingSenderController : SenderController {

    /** The number of times [start] was called. */
    var startCount: Int = 0
        private set

    /** The number of times [stop] was called. */
    var stopCount: Int = 0
        private set

    override fun start() {
        startCount++
    }

    override fun stop() {
        stopCount++
    }
}
