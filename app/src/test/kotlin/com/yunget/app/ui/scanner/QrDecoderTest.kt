package com.yunget.app.ui.scanner

import com.google.zxing.BarcodeFormat
import com.google.zxing.EncodeHintType
import com.google.zxing.qrcode.QRCodeWriter
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class QrDecoderTest {
    @Test
    fun decodesQuarkShareLinkFromLuminanceFrame() {
        val expected = "https://pan.quark.cn/s/abc12345"
        val matrix = QRCodeWriter().encode(
            expected,
            BarcodeFormat.QR_CODE,
            240,
            240,
            mapOf(EncodeHintType.MARGIN to 1),
        )
        val width = matrix.width
        val height = matrix.height
        val luminance = ByteArray(width * height) { index ->
            val x = index % width
            val y = index / width
            if (matrix[x, y]) 0.toByte() else 255.toByte()
        }

        assertEquals(
            expected,
            QrDecoder.decodeLuminance(luminance, width, height, 0, 0, width, height),
        )
    }

    @Test
    fun rejectsTruncatedFrameWithoutThrowing() {
        assertNull(QrDecoder.decodeLuminance(ByteArray(4), 10, 10, 0, 0, 10, 10))
    }

    @Test
    fun decodesQuarkShareLinkFromArgbPixels() {
        val expected = "https://pan.quark.cn/s/argb12345"
        val (pixels, width, height) = encodeQrArgb(
            content = expected,
            darkColor = 0xFF000000.toInt(),
            lightColor = 0xFFFFFFFF.toInt(),
        )
        assertEquals(expected, QrDecoder.decodeArgb(pixels, width, height))
    }

    @Test
    fun decodesInvertedQrFromArgbPixels() {
        val expected = "https://pan.quark.cn/s/invert99"
        val (pixels, width, height) = encodeQrArgb(
            content = expected,
            darkColor = 0xFFFFFFFF.toInt(),
            lightColor = 0xFF000000.toInt(),
        )
        assertEquals(expected, QrDecoder.decodeArgb(pixels, width, height))
    }

    @Test
    fun decodesTransparentBackgroundQrFromArgbPixels() {
        val expected = "https://pan.quark.cn/s/alpha77"
        val (pixels, width, height) = encodeQrArgb(
            content = expected,
            darkColor = 0xFF000000.toInt(),
            lightColor = 0x00000000,
        )
        assertEquals(expected, QrDecoder.decodeArgb(pixels, width, height))
    }

    @Test
    fun returnsNullForBlankAndInvalidArgbInputs() {
        val blank = IntArray(120 * 120) { 0xFFFFFFFF.toInt() }
        assertNull(QrDecoder.decodeArgb(blank, 120, 120))
        assertNull(QrDecoder.decodeArgb(IntArray(0), 10, 10))
        assertNull(QrDecoder.decodeArgb(IntArray(4), 10, 10))
        assertNull(QrDecoder.decodeArgb(IntArray(16), 0, 4))
    }

    @Test
    fun calculatesDownsampleFactorForLargeImages() {
        assertEquals(1, QrDecoder.calculateInSampleSize(1080, 2400))
        assertEquals(2, QrDecoder.calculateInSampleSize(4032, 3024))
        assertEquals(4, QrDecoder.calculateInSampleSize(8000, 6000))
        assertEquals(1, QrDecoder.calculateInSampleSize(0, 100))
    }

    private fun encodeQrArgb(
        content: String,
        darkColor: Int,
        lightColor: Int,
    ): Triple<IntArray, Int, Int> {
        val matrix = QRCodeWriter().encode(
            content,
            BarcodeFormat.QR_CODE,
            240,
            240,
            mapOf(EncodeHintType.MARGIN to 2),
        )
        val width = matrix.width
        val height = matrix.height
        val pixels = IntArray(width * height) { index ->
            val x = index % width
            val y = index / width
            if (matrix[x, y]) darkColor else lightColor
        }
        return Triple(pixels, width, height)
    }
}
