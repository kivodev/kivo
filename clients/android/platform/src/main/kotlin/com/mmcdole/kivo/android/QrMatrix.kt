package com.mmcdole.kivo.android

import com.google.zxing.BarcodeFormat
import com.google.zxing.qrcode.QRCodeWriter

/** A QR code's dark/light modules, without any UI toolkit. */
class QrMatrix(val width: Int, val height: Int, private val cells: BooleanArray) {
    operator fun get(x: Int, y: Int): Boolean = cells[y * width + x]

    companion object {
        /** Encodes [text] into a minimal QR module grid. */
        fun encode(text: String): QrMatrix {
            val matrix = QRCodeWriter().encode(text, BarcodeFormat.QR_CODE, 0, 0)
            val cells = BooleanArray(matrix.width * matrix.height) { i ->
                matrix.get(i % matrix.width, i / matrix.width)
            }
            return QrMatrix(matrix.width, matrix.height, cells)
        }
    }
}
