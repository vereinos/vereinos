# UX-Review Runde 1

## Befunde

1. [niedrig] `web/imkerei/src/components/day-form.tsx` – `DayForm` zeigt bei `layout="card"` die Reihenfolge `[submit, close]`, bei `layout="dialog"` `[close, submit]`. Beide Reihenfolgen und Texte entsprechen genau der Vorgabe aus Spec Punkt 2 und AK3 („Planen“ vor „Jetzt nicht“ in der Karte, Abbrechen zuerst im Dialog). Kein Handlungsbedarf, nur zur Dokumentation geprüft.
2. [niedrig] `inspection-form.tsx`, Konfliktmeldung – Die 409-Behandlung beim Online-Erfassen (`ifOpen: true`) nutzt die vorhandene `MutationError`-Zeile mit `statusOf(save.error) !== 409` unverändert; das Formular bleibt stehen, es gibt keine Navigation, die Meldung ist dieselbe wie bisher bei Bearbeiten. Konsistent, kein neuer Text nötig.
3. [niedrig] „Neue Durchsicht“-Vorbelegung (`useCarried`, `InspectionCreatePage`) – nutzt denselben Hinweis „Vorbelegt aus …“ und „Übernommene Werte leeren“ wie beim Erfassen einer Planung; aus der Warteschlange (`state.from`) bleibt das Verhalten wie heute. Keine neuen i18n-Schlüssel nötig, wie in der Spec angenommen – zutreffend.
4. [niedrig] Lageplan-Obergrenze (`lib/layout.ts`, `MAX_CELLS = 400`) – rein datenseitige Begrenzung, `hive-layout.tsx` unverändert; aus Nutzersicht ändert sich nur, dass bei sehr verstreuten Positionen leere Zellen entfallen statt eines übergroßen Rasters. Kein Text, kein neuer Zustand für Nutzer sichtbar, der nicht schon vorher vorkam.
5. [niedrig] Sammel-Knopf bei stummem Server (`useOfflineBatchReady`, `fromDevice`) – der Knopf „Sammel-Durchsicht starten“ erscheint konsistent nur noch, wenn Daten (Schnappschuss) tatsächlich zum Sammel-Erfassen reichen; vorher hätte er bei totem Server mit Netz ins Leere geführt. Das ist eine Verbesserung des Zustands „Server antwortet nicht“ und braucht keinen eigenen Hinweistext, da der Knopf einfach fehlt wie im bestehenden Offline-Fall.

Der Browserbericht (`WT/.cache/browsercheck/20261103T212221Z`) ist grün, 80/80 Abläufe inklusive `imkerei/lageplan`, `imkerei/sammel-faellig`, `imkerei/sammel-offline`, `imkerei/bearbeiten-offline`, `imkerei/planung` und `imkerei/planung-offline` in allen vier Projekten (Desktop/Mobil, hell/dunkel). Die im Protokoll genannten Hinweise (axe ungeprüft, Ziele < 48 px) sind laut Bericht keine Fehler und nicht neu durch diese Änderung verursacht (Formular-Layout unverändert, nur zusammengeführt).

Geprüfte Punkte ohne Befund:
- Alle sichtbaren Texte (Feldbeschriftungen, Knopftexte, Hinweise) sind unverändert übernommen bzw. per `t(...)` referenziert; keine festen Strings, keine neuen Schlüssel nötig (Spec-Annahme bestätigt durch Diff).
- Zustände: leer/lädt (`<Loading />` bei `useCarried` während des Ladens), Fehler (Konfliktmeldung bei 409), ohne Rechte (`editHives`-Prüfung unverändert), ohne Netz (Offline-Pfad über `useLocalInspections`/Schnappschuss) sind weiterhin behandelt; keine KI-Komponente betroffen.
- Kein neuer Assistent, keine neuen „Später“/„Jetzt nicht“-Anforderungen – Spec verlangt hier auch keine neuen Assistenten, „Jetzt nicht“ bei der Planungskarte bleibt erhalten (`closeLabel={t('planNext.notNow')}`).
- CLI nicht betroffen.

Urteil: OK
