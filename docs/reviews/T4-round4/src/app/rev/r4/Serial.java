package rev.r4;

import java.security.Key;
import java.security.SignedObject;
import javax.crypto.Cipher;
import javax.crypto.SealedObject;

/** Deserialisation entry points other than ObjectInputStream and XMLDecoder. */
public class Serial {
    public Object sealedCipher(SealedObject sealed, Cipher cipher) throws Exception {
        return sealed.getObject(cipher);
    }

    public Object sealedKey(SealedObject sealed, Key key) throws Exception {
        return sealed.getObject(key);
    }

    public Object signed(SignedObject signed) throws Exception {
        return signed.getObject();
    }
}
