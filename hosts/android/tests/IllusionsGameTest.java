package io.github.voobrazimoe.trilogy;

import java.util.Arrays;

public final class IllusionsGameTest {
    static void check(boolean value) { if (!value) throw new AssertionError(); }
    public static void main(String[] args) {
        IllusionsGame game=new IllusionsGame();
        SemanticUi ui=new SemanticUi(game);
        int[][] codes={{59,60,61,68},{59,60,61,62,68}}; // F1 to F4 and F10, for three tables and for four
        for (int[] want : codes) {
            int tables=want.length-1;
            ui.update(SemanticUi.SELECTOR,tables,0);
            check(ui.actions().length==want.length);
            for (int i=0;i<want.length;i++) check(ui.code(ui.actions()[i])==want[i]);
            check(game.cardHint(tables,tables).equals("F10") && game.cardHint(tables,tables-1).equals("F"+tables));
        }
        ui.update(SemanticUi.OPTIONS,0,0);
        check(Arrays.equals(ui.actions(),new String[]{"Up","Down","Select","Back"}));
        for (int t=0;t<4;t++) {
            check(game.tableName(t)!=null);
            int c=game.sideColour(t), high=0, low=255;
            for (int shift=0;shift<24;shift+=8) { high=Math.max(high,c>>shift&255); low=Math.min(low,c>>shift&255); }
            check(high>=0x50 && high<0x68 && high-low<0x30); // muted, as in the other games
        }
        check(game.tableName(4)==null);
        System.out.println("PASS: the menu's cards, keys and the sides' colors");
    }
}
