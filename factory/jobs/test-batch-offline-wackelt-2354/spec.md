# Tests: batch-offline.test.tsx stabilisieren

## Ziel
Der Test „a batch inspection without network … is created, started and worked through on the device; the steps go in their order once the network is back“ in `web/imkerei/src/batch-offline.test.tsx` scheitert unter Last sporadisch mit `no label "Notizen"` (Zeile ~119). Ursache finden und beheben, nicht Zeitlimits hochsetzen.

## Umfang
- Ursache analysieren (z. B. synchrones Suchen nach dem Formular, bevor es nach dem Volkswechsel/Laden gerendert ist; Rennen zwischen IndexedDB-Schnappschuss und Formular; fehlendes `await`/`findBy`).
- Test (und nur falls die Ursache im Code liegt: den Code) so ändern, dass er deterministisch ist. Helfer `field` in `src/test/helpers.tsx` ggf. um eine wartende Variante ergänzen.
- Unter Last nachweisen: z. B. die Datei 20× mit `--sequence.shuffle` bzw. parallel mit CPU-Last laufen lassen; Ergebnis in build.md.
- Liegt die Ursache im Produktcode (echter Fehler), beheben und das in build.md deutlich sagen.

## Nicht im Umfang
Andere wackelige Tests (Eintrag „wackelige Tests unter Last stabilisieren“).

## Akzeptanzkriterien
1. Ursache in build.md benannt.
2. Datei mindestens 20× hintereinander unter Last grün.
3. `./scripts/check` Exit 0.
