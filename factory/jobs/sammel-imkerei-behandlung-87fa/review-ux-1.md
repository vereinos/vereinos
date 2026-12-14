# UX-Review Runde 1

## Befunde
1. [niedrig] `web/imkerei/src/pages/inventory/stock-item-dialog.tsx` (`MinimumFields`) – Mengenfeld und Einheit-Dropdown stehen auf dem Handy jetzt untereinander statt nebeneinander, weil das längere Label „Einheit des Mindestbestands“ sonst das Mengenfeld zu schmal gemacht hätte. Das ist nachvollziehbar und laut Build-Notiz bewusst, macht den Dialog aber einen Schritt länger. Keine Änderung nötig, nur zur Kenntnis.
2. [niedrig] `actionSummary` (`lib/actions.ts`) – Hinweis in `build.md` bestätigt: die Liste zeigt die genaue Menge (`enteredQuantity`) weiterhin mit Tausendertrennung (z. B. „1.500 ml“), während das Feld im Dialog ohne Trennzeichen ist („1500“). Das ist wie die übrige Liste konsistent und nicht Teil des Umfangs, nur als Beobachtung.

## Prüfung im Einzelnen
- **Hinweis „Wartezeit unbekannt“:** Erscheint nur bei „Anderes Mittel“, verständlich formuliert, sagt was zu tun ist (Packungsbeilage). Text ist in de.json und en.json vorhanden und sprachlich passend.
- **Hinweis „Ohne Charge fehlt sie im Bestandsbuch“:** Erscheint bei gewähltem Mittel ohne Charge, verschwindet bei Eingabe, blockiert das Speichern nicht (wie gefordert). Formulierung klar, kein Fachjargon, über `hint`/`aria-describedby` wie das bestehende Muster – für Screenreader zugänglich.
- **Mengenanzeige mit Komma:** `numberText` wird konsistent in `action-form.tsx`, `treatment-fields.tsx`, `feed-types.tsx` und `treatment-products.tsx` verwendet; ungerundet und ohne Tausendertrennung im Feld, wie spezifiziert. „Unverändert speichern“ rundet nichts (laut Build-Notiz per Test abgedeckt).
- **„l“ wie „L“:** Betrifft nur Backend-Anzeigeberechnung, keine neuen Oberflächentexte nötig; gespeicherte Einheit bleibt wie eingegeben.
- **Labels im Lager-Dialog:** „Einheit“ und „Einheit des Mindestbestands“ sind jetzt zwei unterscheidbare, sichtbare Labels statt einem gemeinsamen „Einheit“ mit verstecktem `aria-label` – klarer für alle Nutzer, nicht nur Screenreader.
- **Assistent/Später/Jetzt nicht:** Laut Spec kein Assistent vorgesehen („Bedienung: Kein Assistent“); die Hinweise sind reine Feldhinweise, keine Rückfrage, nichts blockiert das Speichern – passt zum Prinzip „Rückgängig statt Rückfrage“.
- **CLI:** Keine CLI-Ausgaben betroffen.
- **Zustände:** Leer/Lädt/Fehler/ohne Rechte für Mittel-Auswahl unverändert (bestehende Texte `loading`, `failed`, `offline` bleiben). Keine neuen Zustände durch diesen Job eingeführt, die unbedacht wären.
- **i18n:** Alle neuen Texte (`withdrawalUnknown`, `lotMissing`, `minUnit`-Nutzung) sind in `de.json` und `en.json` vorhanden, `i18n.test.tsx` laut Build-Notiz grün.
- **Browserbericht** (`.cache/browsercheck/sammel/report.md`): Exit 0, alle Abläufe (am-stand, bearbeiten-offline, behandlungen) in allen vier Projekten (Desktop/Mobile, hell/dunkel) grün, 0 Befunde. Nur bekannte Hinweise (axe ungeprüft, Ziele < 48 px mobil), keine neuen.

Urteil: OK
