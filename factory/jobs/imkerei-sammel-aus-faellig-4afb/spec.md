# Imkerei 2b-iii-d: Sammel-Durchsicht aus „Heute“/„Überfällig“ starten

## Ziel
Wer am Stand die fälligen Völker durchsehen will, sieht sie unter „Fällige Durchsichten“ („Überfällig“, „Heute“). Danach muss sie heute aber die Sammel-Durchsicht über den Kopf des Stands öffnen und alle Völker von Hand abwählen, die nicht fällig sind. Künftig startet ein Knopf an der Gruppe die Sammel-Durchsicht mit genau diesen Völkern als Vorauswahl. Vor dem Start lässt sich die Auswahl noch ändern, und die geplanten Durchsichten werden beim Erfassen erledigt – auch ohne Netz, wenn die Schnappschüsse da sind.

## Umfang
Nur Oberfläche (`web/imkerei`), keine Änderung am Backend, keine Migration.

- **Vorauswahl über die Adresse:** `pages/batch/batch-new.tsx` liest `?hives=<id>,<id>…` (`useSearchParams`).
  - Liegt der Parameter vor, sind nur die Völker der Runde angekreuzt, die in der Liste stehen. Unbekannte, nicht aktive oder doppelte IDs fallen still weg.
  - Reihenfolge und Liste bleiben wie bisher: alle aktiven Völker der Runde, die übrigen nicht angekreuzt.
  - Bleibt keine gültige ID übrig, ist nichts angekreuzt. Es gilt die bestehende Meldung `batch.pickOne`.
  - Ohne Parameter ändert sich nichts (alle angekreuzt).
  - Mit Vorauswahl steht unter der Liste der Hinweis `batch.preselectedDue` („Vorausgewählt sind die fälligen Völker. Du kannst die Auswahl ändern.“).
  - Sonst bleibt das Anlegen, Starten, Offline-Verhalten, Client-ID und der Entwurf `batch:` unverändert.
- **Knopf an der Gruppe** in `components/planning.tsx`:
  - Ändert nur die Gruppen-Überschrift in `Groups` (Absprache mit `imkerei-planung-erfassen-0889`). Neue optionale Eigenschaft `batch?: { apiaryId: string }`.
  - Ist sie gesetzt und `canEdit` wahr, steht in der Überschriftenzeile der Gruppen `overdue` und `today` ein Knopf „Sammel-Durchsicht starten“ (`ClipboardList`, Variante `outline`, mindestens 48 px hoch).
  - Er ist ein Link auf `/apiaries/<apiaryId>/batch/new?hives=…` mit den eindeutigen Volk-IDs der Gruppe in Listenreihenfolge.
  - Der zugängliche Name nennt die Gruppe: `planning.batchFromGroup` mit `{{group}}`, z. B. „Sammel-Durchsicht mit den Völkern unter ‚Überfällig‘ starten“.
  - Annahme: ein Knopf je Gruppe, kein gemeinsamer Knopf für beide Gruppen. Die anderen Völker lassen sich vor dem Start dazuwählen.
- **Gesetzt in:**
  - `DueInspections` (Stand mit Netz)
  - `OfflineDue` (Stand ohne Netz)
  - `ApiaryDue` (Übersicht, je Stand; Stand aus `apiary.id`)
  - Nicht in `PlannedInspections`/`OfflinePlanned` (Volk-Seite, nur ein Volk).
- **Ohne Netz:** Der Knopf erscheint nur, wenn frische Schnappschüsse `round:<apiaryId>` und `hives:<apiaryId>` auf dem Gerät liegen. Das ist dieselbe Regel wie beim Knopf „Sammel-Durchsicht“ auf der Offline-Stand-Seite (`a.offline.round && a.offline.hives`).
  - Fehlt einer, gibt es keinen Knopf (kein toter Link).
  - Prüfen soll ein kleiner Hook, z. B. `useOfflineBatchReady(apiaryId, enabled)`. Er liest nur IndexedDB, nur ohne Netz und nur bei `canEdit`, ohne Abruf beim Server.
  - Mit Netz ist der Knopf immer da.
- **Planungen erledigen:** Bleibt wie vorhanden. `batch-inspect.tsx` bietet je Volk „geplante Durchsicht erledigen“ an, vorangekreuzt, über `openInspectionId` der Runde. Nach `inspect` wird über `planCancelCommand` mit `ifOpen` abgesagt; ein 409 gilt als erledigt.
  - Kein Umbau. Ein Test belegt, dass der Ablauf aus der Vorauswahl die Planung erledigt.
- **i18n:** neue Schlüssel in `src/locales/de.json` und `en.json` (`planning.batchFromGroup`, `planning.batchStart`, `batch.preselectedDue`).
- **Tests (vitest):**
  - Vorauswahl in `batch-new`: Parameter, unbekannte ID, leer, ohne Parameter.
  - Knopf in `planning.test.tsx`/`overview.test.tsx`: Link mit IDs, nur mit Schreibrecht, ohne Netz nur mit Schnappschüssen.
  - Durchgang mit Vorauswahl, der die Planung absagt.
  - `batch.test.tsx` nur ergänzen, nicht umbauen (parallel `tests-wackelig-a29d`).
- **Browserprüfung:**
  - Neuer Ablauf `imkerei/sammel-faellig` in `web/e2e/flows/imkerei/` (siehe Akzeptanz 6).
  - Tabellenzeile in `docs/browserpruefung.md`.

## Nicht im Umfang
- Backend, neue Endpunkte, Migration.
- Gemeinsamer Knopf „alle fälligen“ über beide Gruppen.
- Völker mit mehreren offenen Planungen: Es wird weiterhin nur die jüngste (`openInspectionId`) erledigt.
- Abweichung zwischen der Tagesgrenze der Gruppen (Ortszeit des Geräts) und `openInspectionId` (UTC-Tag des Servers) kurz nach Mitternacht.
- Einstieg „Durchsicht erfassen“ aus der Planung (Job `imkerei-planung-erfassen-0889`).

## Akzeptanzkriterien
1. Stand mit drei aktiven Völkern, A überfällig, B heute geplant, C ohne Planung. Mit Netz zeigt „Überfällig“ einen Knopf „Sammel-Durchsicht starten“, ebenso „Heute“. Der Knopf unter „Heute“ öffnet die Sammel-Durchsicht mit allen drei Völkern, nur B ist angekreuzt, darunter steht `batch.preselectedDue`.
2. Vor dem Start lässt sich A dazuwählen und B abwählen. „Starten“ legt die Sammel-Durchsicht mit genau der Auswahl an (`hiveIds`, Client-ID wie bisher). Test in vitest.
3. `?hives=` mit einer unbekannten ID und einer gültigen kreuzt nur die gültige an. Nur unbekannte IDs: nichts angekreuzt, „Starten“ zeigt `batch.pickOne`. Ohne Parameter sind alle angekreuzt (unverändert).
4. Konto mit Rolle VIEWER am Stand: kein Knopf an den Gruppen (Übersicht und Stand). Ein direkter Aufruf der Adresse zeigt wie bisher `ForbiddenPage`.
5. Ohne Netz, Stand vorher mit Netz geöffnet: Der Knopf erscheint unter `OfflineDue` und auf der Übersicht. Anlegen und Start gehen in die Warteschlange, die Vorauswahl gilt. Ohne Schnappschuss `round:`/`hives:` gibt es keinen Knopf (Test mit `fake-indexeddb`).
6. Browserprüfung `imkerei/sammel-faellig`, bei 360 px und Desktop, hell und dunkel, axe ohne Befund:
   - Stand mit zwei Völkern anlegen, Volk 1 für heute planen.
   - Stand öffnen, unter „Heute“ „Sammel-Durchsicht starten“: Volk 1 angekreuzt, Volk 2 nicht.
   - Starten, Volk 1 mit „geplante Durchsicht erledigen“ speichern.
   - Danach ist der Stand ohne Eintrag unter „Heute“, und Volk 1 hat eine Durchsicht.
   - Zweiter Teil: dasselbe von der Übersicht aus mit Netz aus. Der Chip zählt die wartenden Einträge, und nach Netz an ist die Planung erledigt.
7. Texte nur über i18n, de und en vollständig (`i18n.test.tsx` grün). Keine festen Farben.

## Sicherheit & Datenschutz
- Keine neue Datenart, keine neuen Schnappschüsse. Die Adresse trägt nur Volk-IDs (keine Namen, keine Notizen). `/vos/records` bleibt unverändert.
- Rechte wie bisher: Den Knopf gibt es nur bei `editHives(role)`. Der Server prüft beim Anlegen weiter über `accessCTE`, und fremde oder umgezogene Völker lehnt er ab.
- Die Vorauswahl ist nur eine Vorbelegung. Der Hook ohne Netz liest nur Schnappschüsse des gebundenen Kontos (Regel aus 2g-ii-e).

## Bedienung
- Kein Assistent. „Abbrechen“ auf der Sammel-Durchsicht-Seite bleibt der Rückweg zum Stand; „Jetzt nicht“ im Durchgang bleibt unverändert.
- Der Knopf steht rechts neben der Gruppen-Überschrift und bricht bei 360 px unter die Überschrift (`flex-wrap`). Das Ziel ist mindestens 48 px groß.
- Texte de/en über i18n. Sichtbar steht kurz „Sammel-Durchsicht starten“, der zugängliche Name nennt die Gruppe.

## Vorbild
Stockkarte/Hive-Pal: Die Sammel-Durchsicht wird dort mit einer Auswahl von Völkern angelegt. Wir übernehmen die Vorauswahl der fälligen Völker im bestehenden Anlege-Dialog, statt einen eigenen Dialog zu bauen.

## Später
- Gemeinsamer Knopf „alle fälligen Völker“ über beide Gruppen und alle offenen Planungen je Volk erledigen.
- Reihenfolge der Vorauswahl nach Fälligkeit (überfällig zuerst) statt in der Reihenfolge der Runde.
