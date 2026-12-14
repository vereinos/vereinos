# UX-Review Runde 1

## Befunde
1. [niedrig] `web/imkerei/src/components/hive-actions.tsx` – Bei einer verwaisten HARVEST-Aktion (`harvestId === null`) erscheint jetzt nur der „Löschen“-Knopf ohne Bearbeiten-Knopf, wie in build.md angenommen. Das ist für Nutzer ungewohnt (sonst immer beide Knöpfe oder keiner), aber nachvollziehbar, da Bearbeiten für eine Ernte ohne Datensatz keinen Sinn ergibt. Kein Änderungsbedarf, nur Hinweis zur Beobachtung bei künftigen Rückmeldungen.
2. [niedrig] `web/imkerei/src/locales/de.json`/`en.json` – `sharing.guestHint` ist recht lang für eine feste Zeile unter der Liste auf 360 px; da es als reiner Fließtext ohne Tooltip gefordert war (spec: „ohne Tooltip, damit er auch auf 360 px … lesbar ist“), ist Zeilenumbruch vorgesehen und unproblematisch.

## Prüfung im Detail
- **Dialog „Helfer hinzufügen“:** Leertext `sharing.nobodyToAdd` ersetzt korrekt `sharing.emptyDirectory` (entfernt, da sonst ungenutzt); `noHelpers`-Hinweis bleibt darunter. Gast-Hinweis `sharing.guestHint` erscheint einmal unter der Liste, nur wenn mindestens ein angezeigter Gast vorhanden ist; Klassen `text-body-medium`/`text-on-surface-variant` passen zu den Vorgaben. Beide Texte in de und en vorhanden, über i18n.
- **Verwaiste Ernte-Aktion:** `ActionButtons` erlaubt jetzt `onEdit` optional; für HARVEST ohne `harvestId` wird nur „Löschen“ angezeigt, mit bestehender Bestätigung (`setDeleting`) und Offline-Sperre (`deleteDisabled={!offline.online}`, `deleteDescribedBy`). Entspricht der Annahme aus build.md, kein Rückfragen-Overhead zusätzlich zur bestehenden Löschbestätigung.
- **Lagerbuchung:** Charge-Feld erscheint nur noch bei Arzneimitteln, Pflichtfeld-Logik bleibt für `purchase && medicine`; bei Nicht-Medikamenten wird `lotNumber` weder angezeigt noch gesendet (Datensparsamkeit, weniger Eingabefelder = kürzerer Ablauf für den häufigeren Fall Material/Futter). Namensvorschlag aus Futtersorte funktioniert wie spezifiziert (überschreibt nur, solange leer oder noch der alte Vorschlag); von Hand geänderte Namen bleiben erhalten – gute Vermeidung doppelter Eingabe ohne Bevormundung.
- **Verfassernamen (Datenschutz/Seitenkanal):** Reine Backend-/API-Änderung ohne eigene Oberflächentexte; wirkt sich nur auf den angezeigten Namen (oder `null`) aus, kein neuer UI-Text nötig.
- **Assistent:** Kein Assistent betroffen, laut spec nicht im Umfang – korrekt, da keine neuen mehrstufigen Prozesse eingeführt werden.
- **i18n:** Alle neuen Texte (`sharing.nobodyToAdd`, `sharing.guestHint`) sind in de.json und en.json vorhanden, keine harten Strings im Code gefunden.
- **Zustände:** Leerzustand des Helfer-Dialogs klar behandelt; Fehlerzustände (Pflichtfeld Charge bei Medikamenten) unverändert; CLI nicht betroffen.

Urteil: OK
