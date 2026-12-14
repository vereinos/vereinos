# Code-Review Runde 1
Prüfungen: ./scripts/check – grün
## Befunde
1. [niedrig] web/topbar/src/styles.ts:123 – `.vh` ist `position: absolute`, aber `.profile-btn` hat (soweit im Diff sichtbar) kein `position: relative`. Der 1-px-Text hängt dann am nächsten positionierten Vorfahren. Wegen `clip-path` und `overflow: hidden` unsichtbar, aber kann bei Rändern ein Scrollen auslösen. Der Lauf `--core` meldet kein seitliches Rollen. → `position: relative` am `.profile-btn` setzen, falls es noch fehlt (eine Zeile).
2. [niedrig] web/e2e/src/pdf.ts:19 – Das Auslesen geht von unkomprimierten Seitenobjekten aus (Skia). Das ist begründet und im Kommentar benannt. Bei Object Streams wirft der Helfer, statt 0 Seiten zu liefern, und der Test wird laut rot. Das ist die richtige Fehlerrichtung. → keine Änderung nötig.
3. [niedrig] web/e2e/flows/core/abkuerzungen.spec.ts:~150 – Abberufen mit Fokusprüfung läuft nur in desktop-hell, das Ernennen in allen vier Projekten. Die Spec verlangt Abberufen nur „wenn ohne neue Daten möglich“. Die Beschränkung ist in build.md mit gemessenen Zeitlimit-Fehlern begründet, und `setTimeout(180_000)` hat Puffer (letzte Messung 2,0 min). Flakiness-Restrisiko: Die vier Projekte warten auf einen Passkey und den Auth-Bucket, die Laufzeit hängt an der Reihenfolge. → Bei Zeitlimit-Fehlern im Dauerbetrieb die Reihenfolge entkoppeln. Jetzt nicht nötig.
4. [niedrig] web/e2e/src/check.ts (`animations`) – Die Wartezeit sank von 2 s auf 1 s und gilt insgesamt vor Screenshot und axe. Das entspricht der Spec (höchstens 1 s). Die zweite Wartephase (`budget > 0`) ist nachvollziehbar kommentiert. `.catch(() => 0)` schluckt Navigationsfehler im evaluate absichtlich. Gesamtzuschlag von 23,7 s ist im Bericht belegt. → keine Änderung.
5. [niedrig] web/e2e/flows/core/abkuerzungen.spec.ts:`expectWraps` – Es ändert `nodeValue` direkt am React-Textknoten und stellt ihn in `finally` wieder her. Ein Re-Render zwischen den beiden Aufrufen könnte den Knoten ersetzen, dann setzt `finally` den alten Knoten wieder ein. Bei den kurzen synchronen `evaluate`-Aufrufen unwahrscheinlich, und der Klick auf `personCopy.open` findet den Knopf über die Rolle. → akzeptabel.

Geprüft ohne Befund:
- Akzeptanz 1 und 2: PDF (1 Seite, quer) nur in Desktop-Projekten, 360-px-Zweig prüft Rollen, Viewport-Lage und mindestens 48 px. Der Gegentest ist belegt (rot mit „Expected > 792, Received 612“).
- Akzeptanz 3 und 4: `expectFocusOn` prüft Fokus und Dialog-Zugehörigkeit, `toBeFocused` wartet automatisch. Der Befund „fi leer, nicht angeboten“ steht in build.md.
- Akzeptanz 5: `axeReason` nimmt nur `messageKey` (per Regex begrenzt) oder die Check-ID, nie den Text. Das passt zum Datenschutz. `undecided` bleibt mit dem alten Format `(ungeprüft)` kompatibel. Drei neue Tests in `report.test.ts` und `pdf.test.ts` in `unit` eingetragen.
- Akzeptanz 6: Die Abweichung bei `color-contrast` (265 statt unter 269) ist in build.md und `docs/browserpruefung.md` begründet, und es wird nichts unterdrückt. `aria-valid-attr-value` und `label-content-name-mismatch` stehen auf 0.
- `aria-controls` neben `aria-haspopup` entfällt in ActionMenu, Kopfleiste und „Mehr“. Die IDs `APPS_ID`, `PROFILE_ID` und `MORE_ID` werden weiter an den Panels benutzt, es bleibt kein toter Code. `useId` ist aus ActionMenu entfernt.
- Profilknopf: Der Name steht als versteckter Text, `title` bleibt, die Initialen sind `aria-hidden`. Der Name beginnt weiter mit den Initialen. Bei einem Knopf ohne Initialen bleibt das `aria-label`.
- Keine neue Abhängigkeit, kein Kern- oder Modulcode, PDF nur im Speicher.

Urteil: OK
