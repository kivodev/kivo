package watch.kivo.vr;

import android.content.Context;
import android.security.keystore.KeyGenParameterSpec;
import android.security.keystore.KeyProperties;
import android.util.AtomicFile;
import android.util.Log;
import java.io.File;
import java.io.FileOutputStream;
import java.nio.charset.StandardCharsets;
import java.security.KeyStore;
import javax.crypto.Cipher;
import javax.crypto.KeyGenerator;
import javax.crypto.SecretKey;
import javax.crypto.spec.GCMParameterSpec;

public final class KivoSession {
    private static final String STORE = "AndroidKeyStore";
    private static final String ALIAS = "watch.kivo.vr.session.v1";
    private static final String TRANSFORM = "AES/GCM/NoPadding";
    private static final int NONCE = 12;

    private static AtomicFile file(Context app) {
        return new AtomicFile(new File(app.getNoBackupFilesDir(),"session.v1"));
    }

    private static KeyStore store() throws Exception {
        KeyStore vault = KeyStore.getInstance(STORE);
        vault.load(null);
        return vault;
    }

    private static SecretKey createKey() throws Exception {
        KeyGenerator generator = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES,STORE);
        generator.init(new KeyGenParameterSpec.Builder(ALIAS,
            KeyProperties.PURPOSE_ENCRYPT | KeyProperties.PURPOSE_DECRYPT)
            .setKeySize(256).setBlockModes(KeyProperties.BLOCK_MODE_GCM)
            .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE).build());
        return generator.generateKey();
    }

    // Bind the session to the exact server and installation that requested it.
    public static String load(Context app,String identity) {
        AtomicFile target = file(app);
        if (!target.getBaseFile().exists()) return null;
        try {
            byte[] bytes = target.readFully();
            SecretKey key = (SecretKey)store().getKey(ALIAS,null);
            if (key == null || bytes.length <= NONCE + 16) return null;
            Cipher cipher = Cipher.getInstance(TRANSFORM);
            cipher.init(Cipher.DECRYPT_MODE,key,new GCMParameterSpec(128,bytes,0,NONCE));
            cipher.updateAAD(identity.getBytes(StandardCharsets.UTF_8));
            return new String(cipher.doFinal(bytes,NONCE,bytes.length-NONCE),StandardCharsets.UTF_8);
        } catch (Exception e) {
            Log.w("KivoSession","Restore unavailable " + e.getClass().getSimpleName());
            return null;
        }
    }

    public static boolean save(Context app,String identity,String token) {
        clear(app);
        AtomicFile target = file(app);
        FileOutputStream out = null;
        try {
            Cipher cipher = Cipher.getInstance(TRANSFORM);
            cipher.init(Cipher.ENCRYPT_MODE,createKey());
            cipher.updateAAD(identity.getBytes(StandardCharsets.UTF_8));
            byte[] encrypted = cipher.doFinal(token.getBytes(StandardCharsets.UTF_8));
            if (cipher.getIV().length != NONCE) return false;
            out = target.startWrite();
            out.write(cipher.getIV());
            out.write(encrypted);
            target.finishWrite(out);
            out = null;
            if (token.equals(load(app,identity))) return true;
        } catch (Exception e) {
            if (out != null) target.failWrite(out);
            Log.w("KivoSession","Save unavailable " + e.getClass().getSimpleName());
        }
        clear(app);
        return false;
    }

    public static void clear(Context app) {
        file(app).delete();
        try { store().deleteEntry(ALIAS); }
        catch (Exception e) { Log.w("KivoSession","Key deletion unavailable"); }
    }
}
