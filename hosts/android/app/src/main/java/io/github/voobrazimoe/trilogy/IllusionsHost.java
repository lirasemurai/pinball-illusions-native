package io.github.voobrazimoe.trilogy;

import java.util.List;

public class IllusionsHost extends HostActivity {
    static final PickedGame.Names FILES=new PickedGame.Names(List.of("illusion.exe"),List.of("music"),"illusion",
            List.of(".adf",".ipf",".cue",".mnu")); // of the Amiga versions
    @Override Game game() { return new IllusionsGame(); }
    @Override GameData data() {
        return new PickedData(this,FILES,
                "No Pinball Illusions found there. Select the GOG installer, or the folder with ILLUSION.EXE or with the images of all four Amiga disks.");
    }
}
