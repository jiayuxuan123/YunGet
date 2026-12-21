package com.yunget.app.ui

import androidx.compose.material3.SnackbarHostState
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Before
import org.junit.Test

/**
 * 回归验证 SnackbarController 多宿主快速挂载/注销不会导致队列死锁或跨宿主错投。
 */
class SnackbarControllerTest {
    @Before
    fun setUp() {
        SnackbarController.resetForTest()
    }

    @After
    fun tearDown() {
        SnackbarController.resetForTest()
    }

    @Test
    fun onlyTopHostPollsQueuedEventsAndUnregisterHandsBackToMainHost() {
        val mainHost = SnackbarHostState()
        val sheetHost = SnackbarHostState()

        SnackbarController.registerHost(mainHost)
        SnackbarController.registerHost(sheetHost)
        SnackbarController.show("第一条")
        SnackbarController.show("第二条")

        // 栈顶为 sheetHost 时，mainHost 绝不能抢消费
        assertNull(SnackbarController.pollNextFor(mainHost))
        assertEquals("第一条", SnackbarController.pollNextFor(sheetHost)?.message)

        // sheetHost 突然注销离开组合后，控制权必须立刻回落给 mainHost
        SnackbarController.unregisterHost(sheetHost)
        assertNull(SnackbarController.pollNextFor(sheetHost))
        assertEquals("第二条", SnackbarController.pollNextFor(mainHost)?.message)
        assertEquals(0, SnackbarController.pendingCount())
    }

    @Test
    fun queueIsBoundedAndDropsOldestUnderBurst() {
        val mainHost = SnackbarHostState()
        SnackbarController.registerHost(mainHost)
        for (i in 1..64) {
            SnackbarController.show("msg-$i")
        }
        assertEquals(32, SnackbarController.pendingCount())
        assertEquals("msg-33", SnackbarController.pollNextFor(mainHost)?.message)
    }
}
