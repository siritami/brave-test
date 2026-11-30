package dev.braveorigin.proxy

import java.security.KeyStore
import java.security.cert.X509Certificate

object Certificates {
    /**
     * Returns true when the exact CA certificate is present in Android's
     * trusted credential store (system or user).
     */
    fun isInstalled(der: ByteArray): Boolean = try {
        val keyStore = KeyStore.getInstance("AndroidCAStore")
        keyStore.load(null, null)
        keyStore.aliases().toList().any { alias ->
            val certificate = keyStore.getCertificate(alias) as? X509Certificate
            certificate != null && certificate.encoded.contentEquals(der)
        }
    } catch (t: Throwable) {
        false
    }
}
