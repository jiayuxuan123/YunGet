package com.yunget.app.ui.scanner

import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.net.Uri
import com.google.zxing.BarcodeFormat
import com.google.zxing.BinaryBitmap
import com.google.zxing.DecodeHintType
import com.google.zxing.LuminanceSource
import com.google.zxing.MultiFormatReader
import com.google.zxing.PlanarYUVLuminanceSource
import com.google.zxing.RGBLuminanceSource
import com.google.zxing.common.GlobalHistogramBinarizer
import com.google.zxing.common.HybridBinarizer

/** Pure ZXing adapter so camera frames, gallery images, and tests share the same decode logic. */
internal object QrDecoder {
    const val MAX_IMAGE_DIMENSION = 1600

    private val hints = mapOf(
        DecodeHintType.POSSIBLE_FORMATS to listOf(BarcodeFormat.QR_CODE),
        DecodeHintType.TRY_HARDER to true,
    )

    fun decodeLuminance(
        data: ByteArray,
        dataWidth: Int,
        dataHeight: Int,
        left: Int,
        top: Int,
        width: Int,
        height: Int,
    ): String? {
        if (data.isEmpty() || dataWidth <= 0 || dataHeight <= 0 || width <= 0 || height <= 0) return null
        if (data.size.toLong() < dataWidth.toLong() * dataHeight.toLong()) return null
        if (left < 0 || top < 0 || left + width > dataWidth || top + height > dataHeight) return null
        return runCatching {
            val source = PlanarYUVLuminanceSource(
                data,
                dataWidth,
                dataHeight,
                left,
                top,
                width,
                height,
                false,
            )
            decodeWithHybrid(MultiFormatReader().apply { setHints(hints) }, source)
        }.getOrNull()
    }

    /**
     * Decodes a QR code from ARGB pixels using Hybrid + GlobalHistogram binarizers
     * on both normal and inverted luminance to improve screenshot recognition.
     */
    fun decodeArgb(pixels: IntArray, width: Int, height: Int): String? {
        if (pixels.isEmpty() || width <= 0 || height <= 0) return null
        val required = width.toLong() * height.toLong()
        if (required > pixels.size.toLong() || required > Int.MAX_VALUE.toLong()) return null
        val pixelCount = required.toInt()
        val normalized = flattenAlphaToWhite(pixels, pixelCount)
        return runCatching {
            val source = RGBLuminanceSource(width, height, normalized)
            decodeWithFallbacks(source)
        }.getOrNull()
    }

    /**
     * Decodes a QR code from an Android [Bitmap], downsampling large bitmaps so the
     * longest edge stays within [maxDimension] to avoid excessive memory usage.
     */
    fun decodeBitmap(bitmap: Bitmap, maxDimension: Int = MAX_IMAGE_DIMENSION): String? {
        if (bitmap.isRecycled || bitmap.width <= 0 || bitmap.height <= 0 || maxDimension <= 0) return null
        var working: Bitmap = bitmap
        var ownsWorking = false
        return try {
            val maxSide = maxOf(working.width, working.height)
            if (maxSide > maxDimension) {
                val scale = maxDimension.toFloat() / maxSide.toFloat()
                val targetW = (working.width * scale).toInt().coerceAtLeast(1)
                val targetH = (working.height * scale).toInt().coerceAtLeast(1)
                val scaled = Bitmap.createScaledBitmap(working, targetW, targetH, true)
                if (scaled !== working) {
                    working = scaled
                    ownsWorking = true
                }
            }
            if (working.config == Bitmap.Config.HARDWARE) {
                val copy = working.copy(Bitmap.Config.ARGB_8888, false) ?: return null
                if (ownsWorking) working.recycle()
                working = copy
                ownsWorking = true
            }
            val w = working.width
            val h = working.height
            val pixels = IntArray(w * h)
            working.getPixels(pixels, 0, w, 0, 0, w, h)
            decodeArgb(pixels, w, h)
        } catch (_: OutOfMemoryError) {
            null
        } catch (_: Throwable) {
            null
        } finally {
            if (ownsWorking && !working.isRecycled) {
                working.recycle()
            }
        }
    }

    /** Decodes a QR code from a content [Uri] using two-pass downsampling to avoid OOM. */
    fun decodeImageUri(
        context: Context,
        uri: Uri,
        maxDimension: Int = MAX_IMAGE_DIMENSION,
    ): String? {
        if (maxDimension <= 0) return null
        val resolver = context.contentResolver
        return try {
            val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
            resolver.openInputStream(uri)?.use { stream ->
                BitmapFactory.decodeStream(stream, null, bounds)
            } ?: return null
            if (bounds.outWidth <= 0 || bounds.outHeight <= 0) return null

            val options = BitmapFactory.Options().apply {
                inSampleSize = calculateInSampleSize(bounds.outWidth, bounds.outHeight, maxDimension)
                inPreferredConfig = Bitmap.Config.ARGB_8888
            }
            val decoded = resolver.openInputStream(uri)?.use { stream ->
                BitmapFactory.decodeStream(stream, null, options)
            } ?: return null
            try {
                decodeBitmap(decoded, maxDimension)
            } finally {
                if (!decoded.isRecycled) {
                    decoded.recycle()
                }
            }
        } catch (_: OutOfMemoryError) {
            null
        } catch (_: Throwable) {
            null
        }
    }

    internal fun calculateInSampleSize(
        width: Int,
        height: Int,
        maxDimension: Int = MAX_IMAGE_DIMENSION,
    ): Int {
        if (width <= 0 || height <= 0 || maxDimension <= 0) return 1
        var sampleSize = 1
        val maxSide = maxOf(width, height)
        while (maxSide / (sampleSize * 2) >= maxDimension) {
            sampleSize *= 2
        }
        return sampleSize
    }

    private fun decodeWithFallbacks(source: LuminanceSource): String? {
        val reader = MultiFormatReader().apply { setHints(hints) }
        val inverted = source.invert()
        val candidates = arrayOf(
            HybridBinarizer(source),
            GlobalHistogramBinarizer(source),
            HybridBinarizer(inverted),
            GlobalHistogramBinarizer(inverted),
        )
        for (binarizer in candidates) {
            val result = runCatching {
                reader.decodeWithState(BinaryBitmap(binarizer))
                    ?.text
                    ?.trim()
                    ?.takeIf { it.isNotEmpty() }
            }.getOrNull()
            reader.reset()
            if (result != null) return result
        }
        return null
    }

    private fun decodeWithHybrid(reader: MultiFormatReader, source: LuminanceSource): String? {
        return reader.decodeWithState(BinaryBitmap(HybridBinarizer(source)))
            ?.text
            ?.trim()
            ?.takeIf { it.isNotEmpty() }
    }

    private fun flattenAlphaToWhite(pixels: IntArray, count: Int): IntArray {
        var hasAlpha = false
        for (i in 0 until count) {
            if ((pixels[i] ushr 24) != 0xFF) {
                hasAlpha = true
                break
            }
        }
        if (!hasAlpha) return pixels
        return IntArray(count) { i ->
            val pixel = pixels[i]
            val a = pixel ushr 24
            if (a == 0xFF) {
                pixel
            } else {
                val invA = 255 - a
                val r = (((pixel ushr 16) and 0xFF) * a + 255 * invA) / 255
                val g = (((pixel ushr 8) and 0xFF) * a + 255 * invA) / 255
                val b = ((pixel and 0xFF) * a + 255 * invA) / 255
                (0xFF shl 24) or (r shl 16) or (g shl 8) or b
            }
        }
    }
}
