# UX-Review Runde 1

## Befunde

1. [niedrig] `web/app/src/pages/admin-import.tsx`, Fehlerzustand „erstes Blatt leer/kaputt“ – Scheitert die erste Vorschau (z. B. `invalid_xlsx`/`invalid_ods`/`too_many_rows` auf dem ersten Blatt), zeigt Schritt 1 nur die allgemeine Dateifehlermeldung; die Blattauswahl erscheint gar nicht, weil es noch keine `sheets`-Liste gibt. Für eine ehrenamtliche Kassiererin, deren erstes Blatt z. B. eine leere „Deckblatt“-Seite ist, bleibt im Assistenten kein Hinweis darauf, dass ein anderes Blatt helfen könnte – der Ausweg (`vos … --sheet` oder Blatt im Tabellenprogramm nach vorn schieben) steht nur in `docs/import.md` unter „Später“, nicht im UI-Text. Das ist eine bewusst dokumentierte Lücke (build.md, Akzeptanzkriterien nennen sie nicht), aber betroffene Admins ohne Terminal-Zugang finden ohne fremde Hilfe keinen Weg weiter. → Vorschrift, die allgemeine Dateifehlermeldung bei XLSX/ODS optional um einen Satz zu ergänzen („Hat die Datei mehrere Tabellenblätter und ist nur das erste betroffen, hilft es, ein anderes Blatt nach vorn zu verschieben.“); kann auch für einen Folgejob zurückgestellt werden, da das Problem damit nicht häufiger als vorher (XLSX las bereits nur Blatt 1) und sauber dokumentiert ist.

## Prüfung im Einzelnen

- **Blattauswahl verständlich:** Ja. Auswahl „Tabellenblatt“ zeigt die echten Blattnamen, mit Fallback „Blatt N“ für unbenannte/leere Namen (`clubImport.sheet.unnamed`); erscheint nur bei > 1 Blatt, wie gefordert. Text in de/en klar ohne Fachjargon.
- **Wechsel des Blatts:** Lädt die Vorschau neu, schlägt die Zuordnung für die neue Kopfzeile neu vor, setzt die KI-Kopfzeilen-Bestätigung zurück (`setHeaderConfirmed(false)`) und hält bei Fehler (z. B. unlesbares Blatt) die bisherige Auswahl – kein Sackgassen-Zustand. Entspricht Spec Punkt 7.
- **Fehlertexte `invalid_ods`/`ods_too_large`/`invalid_sheet` de/en:** Vorhanden, konsistent mit dem bestehenden Ton (`invalid_xlsx`-Analoga), sagen was zu tun ist (Datei neu speichern als .ods/.xlsx/CSV bzw. Datei erneut wählen). CLI-Texte (`core/cmd/vos/import.go`) verwenden dieselben Begriffe wie die Oberfläche.
- **CLI `--sheet` und Hinweis:** `--sheet N` ist 1-basiert (wie in Tabellenkalkulationen üblich, anders als der 0-basierte API-Index – im Code dokumentiert und für Vorstände ohne Entwicklerhintergrund die richtige Wahl). Hilfetext in `main.go` und Fehlermeldung bei falschem Bereich sind klar; der Laufzeit-Hinweis „Sheet N of M read; --sheet chooses another.“ erscheint nur bei mehreren Blättern, zeigt nie Blattnamen (Datenschutzvorgabe eingehalten).
- **Lücke „erstes Blatt leer/kaputt“:** Siehe Befund oben; Ausweg ist technisch vorhanden (CLI `--sheet`, Blatt verschieben) und in `docs/import.md` unter „Später“ sauber benannt, aber nicht in der Oberfläche selbst sichtbar.
- **Doku `docs/import.md`:** Vollständig aktualisiert (Erkennung, Blattauswahl als eigener Abschnitt, ODS-Zelltypen/Grenzen, API-Felder, CLI-Beispiel mit `--sheet`, Prüfprotokoll-Details, „Später“-Liste mit der obigen Lücke). Für Vereins-Admins verständlich, technische Details (Zip-Grenzen etc.) sind klar als solche abgegrenzt.
- **Assistent „Später“/„Jetzt nicht“:** Bleibt erhalten; „Später“ merkt sich jetzt zusätzlich den Blattindex (nie den Namen), „Jetzt nicht“ unverändert. Stimmt mit Akzeptanzkriterium 7 überein.
- **i18n:** Alle neuen Texte in de.json/en.json, keine hardcodierten Strings im Diff gefunden.

Urteil: OK
