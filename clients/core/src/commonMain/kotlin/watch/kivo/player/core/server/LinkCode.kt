package watch.kivo.player.core.server

/** A link code as typed or scanned, with the ID of the server the asking device is on when the QR code named it. */
data class LinkCode(val code: String, val server: String?) {
    companion object {
        /**
         * The link code in what was typed or scanned: the `code` and `server`
         * of a `/link?code=K7Q2M9&server=…` address or `kivo://link?…` link
         * from a QR code, or a typed code in any case, with or without spaces
         * or a hyphen; null when there's no six-character code.
         */
        fun parseOrNull(text: String): LinkCode? {
            val params = text.substringAfter('?', "").split('&').associate { it.substringBefore('=') to it.substringAfter('=', "") }
            val code = (params["code"] ?: text).filter { it.isLetterOrDigit() }.uppercase()
            if (code.length != LINK_CODE_LENGTH) return null
            return LinkCode(code, params["server"]?.takeIf { it.isNotEmpty() })
        }
    }
}

private const val LINK_CODE_LENGTH = 6
