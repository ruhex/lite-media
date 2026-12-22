package com.litemedia.tv.player

/**
 * Pure, stateless-friendly D-pad scrubbing physics for Android TV timelines.
 * Accelerates smoothly from 10s up to 120s on rapid taps or key-hold so any point in a
 * 2-hour movie is reachable in ~3 seconds without hammering ExoPlayer with seek calls.
 */
class ScrubController {
    private var streak = 0
    private var lastKeyTimeMs = 0L

    fun nextTargetMs(
        currentPosMs: Long,
        activeTargetMs: Long,
        isScrubbing: Boolean,
        durationMs: Long,
        direction: Int,
        nowMs: Long = System.currentTimeMillis(),
    ): Long {
        streak = if (nowMs - lastKeyTimeMs < 420L) (streak + 1).coerceAtMost(40) else 0
        lastKeyTimeMs = nowMs

        val stepMs = when {
            streak >= 18 -> 120_000L
            streak >= 10 -> 60_000L
            streak >= 5 -> 30_000L
            streak >= 2 -> 15_000L
            else -> 10_000L
        }
        val base = if (isScrubbing) activeTargetMs else currentPosMs.coerceAtLeast(0L)
        val maxPos = if (durationMs > 0L) durationMs else Long.MAX_VALUE / 2
        return (base + direction * stepMs).coerceIn(0L, maxPos)
    }

    fun reset() {
        streak = 0
        lastKeyTimeMs = 0L
    }
}
