package dev.braveorigin.proxy

import android.content.ContentUris
import android.content.ContentValues
import android.content.Context
import android.net.Uri
import android.os.Build
import android.provider.MediaStore
import android.util.Base64
import java.io.File
import java.security.KeyFactory
import java.security.KeyStore
import java.security.PrivateKey
import java.security.cert.CertificateFactory
import java.security.cert.X509Certificate
import java.security.spec.PKCS8EncodedKeySpec

/**
 * Keeps a copy of the CA (certificate + private key) in the public Downloads
 * collection so a reinstall can reuse the same trust anchor. App-private files
 * are deleted by Android on uninstall, which is why this copy exists.
 *
 * The bundle is a PKCS#12 file protected by a fixed password. It is a
 * convenience copy, not a security boundary: delete it when the proxy is no
 * longer needed.
 */
object CaBundle {

    private const val FILE_NAME = "brave-origin-proxy-ca.p12"
    private const val RELATIVE_PATH = "Download/BraveOriginProxy/"
    private const val MIME_TYPE = "application/x-pkcs12"
    private const val PASSWORD = "brave-origin-proxy-ca"

    fun location(): String = RELATIVE_PATH + FILE_NAME

    fun exists(context: Context): Boolean = find(context) != null

    /**
     * Restores the CA from Downloads when the app-private key pair is missing.
     * Returns true when a bundle was imported.
     */
    fun restoreIfNeeded(context: Context, filesDir: File): Boolean {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.Q) return false
        val pki = File(filesDir, "pki")
        if (File(pki, "ca.crt").exists() && File(pki, "ca.key").exists()) return false
        val uri = find(context) ?: return false
        return try {
            val keyStore = KeyStore.getInstance("PKCS12")
            context.contentResolver.openInputStream(uri)?.use {
                keyStore.load(it, PASSWORD.toCharArray())
            } ?: return false
            val alias = keyStore.aliases().toList().firstOrNull { keyStore.isKeyEntry(it) } ?: return false
            val key = keyStore.getKey(alias, PASSWORD.toCharArray()) as? PrivateKey ?: return false
            val certificate = keyStore.getCertificate(alias) as? X509Certificate ?: return false

            pki.mkdirs()
            File(pki, "ca.crt").writeText(pem("CERTIFICATE", certificate.encoded))
            File(pki, "ca.key").writeText(pem("PRIVATE KEY", key.encoded))
            // Force the Go side to issue a new leaf for the restored CA.
            File(pki, "server.crt").delete()
            File(pki, "server.key").delete()
            true
        } catch (t: Throwable) {
            false
        }
    }

    /**
     * Writes the current CA to Downloads. Returns false on API < 29 or when the
     * copy cannot be written.
     */
    fun save(context: Context, filesDir: File): Boolean {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.Q) return false
        val certFile = File(filesDir, "pki/ca.crt")
        val keyFile = File(filesDir, "pki/ca.key")
        if (!certFile.exists() || !keyFile.exists()) return false
        return try {
            val certificate = CertificateFactory.getInstance("X.509")
                .generateCertificate(certFile.inputStream()) as X509Certificate
            val key = KeyFactory.getInstance(certificate.publicKey.algorithm)
                .generatePrivate(PKCS8EncodedKeySpec(pemDecode(keyFile.readText())))
            val keyStore = KeyStore.getInstance("PKCS12")
            keyStore.load(null, null)
            keyStore.setKeyEntry("ca", key, PASSWORD.toCharArray(), arrayOf(certificate))

            val resolver = context.contentResolver
            val existing = find(context)
            val uri = existing ?: resolver.insert(
                MediaStore.Downloads.EXTERNAL_CONTENT_URI,
                ContentValues().apply {
                    put(MediaStore.Downloads.DISPLAY_NAME, FILE_NAME)
                    put(MediaStore.Downloads.MIME_TYPE, MIME_TYPE)
                    put(MediaStore.Downloads.RELATIVE_PATH, RELATIVE_PATH)
                    put(MediaStore.Downloads.IS_PENDING, 1)
                },
            ) ?: return false

            try {
                resolver.openOutputStream(uri)?.use {
                    keyStore.store(it, PASSWORD.toCharArray())
                } ?: return false
                if (existing == null) {
                    resolver.update(
                        uri,
                        ContentValues().apply { put(MediaStore.Downloads.IS_PENDING, 0) },
                        null,
                        null,
                    )
                }
                true
            } catch (t: Throwable) {
                if (existing == null) {
                    resolver.delete(uri, null, null)
                }
                false
            }
        } catch (t: Throwable) {
            false
        }
    }

    private fun find(context: Context): Uri? {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.Q) return null
        return try {
            context.contentResolver.query(
                MediaStore.Downloads.EXTERNAL_CONTENT_URI,
                arrayOf(MediaStore.Downloads._ID),
                "${MediaStore.Downloads.DISPLAY_NAME}=?",
                arrayOf(FILE_NAME),
                "${MediaStore.Downloads.DATE_MODIFIED} DESC",
            )?.use { cursor ->
                if (cursor.moveToFirst()) {
                    ContentUris.withAppendedId(
                        MediaStore.Downloads.EXTERNAL_CONTENT_URI,
                        cursor.getLong(0),
                    )
                } else {
                    null
                }
            }
        } catch (t: Throwable) {
            null
        }
    }

    private fun pem(type: String, der: ByteArray): String {
        val body = Base64.encodeToString(der, Base64.NO_WRAP)
        return buildString {
            append("-----BEGIN $type-----\n")
            body.chunked(64).forEach { append(it).append('\n') }
            append("-----END $type-----\n")
        }
    }

    private fun pemDecode(text: String): ByteArray {
        val body = text.lineSequence()
            .filterNot { it.startsWith("-----") }
            .joinToString("")
        return Base64.decode(body, Base64.DEFAULT)
    }
}
