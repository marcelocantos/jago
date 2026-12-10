// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r7;

import com.sun.media.sound.JARSoundbankReader;
import java.io.IOException;
import java.net.URL;
import javax.sound.midi.InvalidMidiDataException;
import javax.sound.midi.Soundbank;

/**
 * Public method of a concealed JDK class. getSoundbank(URL) reads
 * META-INF/services names and Class.forName's each one.
 */
public class Sound {
    public Soundbank run(URL url) throws InvalidMidiDataException, IOException {
        return new JARSoundbankReader().getSoundbank(url);
    }
}
