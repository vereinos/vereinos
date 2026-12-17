## Runde 1
Status: FERTIG
Commits: 3553530a3 Add a data protection note when adding a publisher
Geändert:
- `web/app/src/components/module-publishers.tsx`: fünfter Listenpunkt `modules.publishers.wizard.explain.privacy` im Schritt `explain`, nach `rights`, vor `address`; Hilfe-Link unverändert.
- `web/app/src/locales/de.json`, `en.json`: neuer Schlüssel mit dem Wortlaut aus der Spec.
- `web/app/src/pages/admin-modules-publishers.test.tsx`: bestehender Test „explains, keeps …“ prüft jetzt in `[data-wizard-step="explain"]`, dass der deutsche Datenschutz-Punkt mit „Vertrag zur Auftragsverarbeitung (Art. 28 DSGVO)“ da ist und direkt auf den Rechte-Punkt folgt.
- `docs/hilfe/de/module-anbieter.md`, `docs/hilfe/en/module-anbieter.md`: neuer Abschnitt „Datenschutz“ / „Data protection“ `{#datenschutz}` zwischen „nicht von VereinOS“ und „Anbieter hinzufügen“ (4 Sätze, Begriffe wie in `ki.md` „Auftragsverarbeitung“); im Abschnitt „Anbieter hinzufügen“ ein Halbsatz mit Verweis auf `#datenschutz`.
Prüfungen:
- `./scripts/check` – grün (inkl. Web-Typecheck/vitest nach `pnpm install` im Worktree; ohne node_modules hatte check den Web-Teil übersprungen).
- `./scripts/browsercheck --core` – exit 0, 212/212 grün (53 Abläufe × 4 Projekte, u. a. core/modul-anbieter bei 360 px hell/dunkel), 332 Tests bestanden; nur die üblichen Hinweise „axe ungeprüft“ (color-contrast, 116), keine Befunde. Kalender-Ablauf und „disk I/O error“ traten diesmal nicht auf.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- `docs/hilfe/hilfe_test.go` begrenzt Hilfeseiten auf 60 Zeilen; mit dem neuen Abschnitt wären es 63 gewesen. Statt die Grenze zu erhöhen, steht der Verweis als Halbsatz im ersten Absatz von „Anbieter hinzufügen“, und der Absatz zu **Später**/**Jetzt nicht** ist an den vorherigen Absatz über den Assistenten angehängt (beide de/en, Inhalt unverändert). Seiten jetzt 59 Zeilen.
- Hilfetext und Assistent sagen „meist“ und geben keine Zusage, dass ein Vertrag entbehrlich ist; keine Wörter aus `vocabulary_test.go` (Test grün).

## Runde 2
Status: FERTIG
Commits: 61f64012b Tie the processing agreement note to data reaching the publisher
Geändert:
- `web/app/src/locales/de.json`, `en.json`: `explain.privacy` knüpft den Vertrag an den Datenfluss zum Anbieter („Bekommt der Anbieter solche Daten, etwa weil sein Modul sie ihm schickt oder er euren Server betreut, braucht ihr mit ihm meist …“), endet mit „Fragt ihn danach.“ / „Ask the publisher about it.“; kürzer als in Runde 1 (Satz „auch in Modulen dieses Anbieters“ entfallen).
- `docs/hilfe/de|en/module-anbieter.md`: Abschnitt „Datenschutz“ mit derselben Bedingung (Modul darf ins Internet und schickt die Angaben, oder Anbieter betreut den Server), „meist“ bleibt; en „before you add the publisher“. In „Anbieter hinzufügen“ eigener Satz „Ob ihr einen Vertrag zur Auftragsverarbeitung braucht, klärt ihr vorher mit dem Anbieter, siehe [Datenschutz](#datenschutz).“ Absatz zu **Später**/**Jetzt nicht** wieder eigenständig. Zeilen gespart, Grenze 60 unverändert (Seiten 59 Zeilen): Der Satz zu Prüfprotokoll/Mitteilung beim Hinzufügen steht jetzt am Ende des Absatzes über das Hinzufügen; „Ein Anbieter kann nie Module von VereinOS ersetzen oder für VereinOS unterschreiben“ wanderte in den Abschnitt „Wer ein Modul herausgibt“; der doppelte Satz „Ein Modul bekommt nur die Rechte … entfernen“ entfiel (steht sinngemäß in „Was ‚nicht von VereinOS‘ heißt“, „Abo beenden“ und im Assistenten).
- `web/app/src/pages/admin-modules-publishers.test.tsx`: prüft zusätzlich „Bekommt der Anbieter solche Daten“ und „Fragt ihn danach.“.
Prüfungen: ./scripts/check – grün (inkl. Web: app 3520 Tests). Browsercheck --core nicht wiederholt: Oberfläche nur im Text geändert (laut Auftrag).
Review-Punkte:
- Security 1 [mittel] Bedingung Datenfluss zum Anbieter – behoben (Assistent, Hilfe de/en, vitest).
- Code 1 [niedrig] fachlich verkürzt – behoben (wie Security 1).
- Code 2 / UX 3 [niedrig] Halbsatz mit Semikolon, setzt Vertrag voraus, ihr/dir gemischt – behoben: eigener Satz in Ihr-Form „Ob ihr … braucht“. Die übrigen Sätze der Seite in du-Form sind Bestand und blieben.
- Code 3 / UI 1 / UX 2 [niedrig] angehängter Absatz Später/Jetzt nicht – behoben, an anderer Stelle gekürzt (s. o.).
- UI 2 / UX 1 [niedrig] Punkt zu lang, kein nächster Schritt – behoben: kürzer, endet mit „Fragt ihn danach.“
- UX 4 [niedrig] „before you add it“ mehrdeutig – behoben.
Hinweise für Reviewer: Ihr-Form gilt für die neuen Sätze; die übrigen Listenpunkte des Assistenten („denen du … zustimmst“, „Füge nur …“) sind Bestand in du-Form und wurden nicht umgestellt (außerhalb des Umfangs). Bitte prüfen, ob der Wegfall des doppelten Rechte-/Entfernen-Satzes in „Anbieter hinzufügen“ in Ordnung ist.

## Merge mit main
main (mit CHANGELOG.md, Phase 2d) per `git merge main` in den Branch geholt, ohne Konflikte. In `CHANGELOG.md` unter „Unveröffentlicht (2026.12.6) → Kern und Paket → Neu“ eine Zeile zum Datenschutz-Hinweis im Assistenten „Anbieter hinzufügen“ ergänzt, mit Link auf `docs/hilfe/de/module-anbieter.md#datenschutz`. ./scripts/check – grün. Commit: 9ba9add4d Note the publisher data protection hint in the changelog
