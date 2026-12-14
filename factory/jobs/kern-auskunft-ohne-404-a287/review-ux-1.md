# UX-Review Runde 1

Nicht betroffen.

Die Änderung ersetzt eine technische 404-Antwort durch `200 null` im leeren Zustand der Datenauskunft und passt den Client (`apiGetOrNull`, `getExport`) entsprechend an. Der sichtbare Zustand der Seite „Meine Daten“ und der Mitgliedsseite bleibt unverändert: weiterhin erscheint der leere Zustand mit dem Button „Auskunft anfordern“, ohne Fehlermeldung – das belegen die angepassten Tests in `my-data.test.tsx` für beide Fälle (`200 null` und, zur Abwärtskompatibilität mit älteren Kernen, weiterhin `404`). Es gibt keine neuen oder geänderten Texte für Menschen, keine neuen i18n-Schlüssel, keine CLI-Ausgabe.

Der neue Ablauf `web/e2e/flows/core/verarbeitungsverzeichnis.spec.ts` ist eine reine Prüfung (Browserprüfung), kein Eingriff in die Oberfläche der Verarbeitungsverzeichnis-Seite selbst; er klickt nichts an, was einen Zustand ändert, und führt keine neuen Texte ein. Die Doku-Anpassungen (`docs/browserpruefung.md`, `docs/datenschutz/auskunft.md`) beschreiben nur das technische Verhalten, nicht die Oberfläche.

Urteil: OK
