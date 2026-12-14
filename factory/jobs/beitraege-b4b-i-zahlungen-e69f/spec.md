# Beiträge B4b-i: Oberfläche Zahlungen, Verrechnung, Erstattung, Storno/Korrektur

## Ziel
Seit B4a sieht die Kassenwartin in der Sollliste, wer was schuldet. Zahlungen, Storno, Korrektur, Verrechnung und Erstattung gehen aber bisher nur über die API (B1b). Danach erledigt sie das alles in der Oberfläche, auch am Handy. Weil Posten und Zahlungen unveränderliche Belege sind, bestätigt sie jeden Schritt vorher, und jede Ablehnung des Servers bekommt einen verständlichen Text (Konzept Abschnitte 4 und 5.7).

## Umfang
- **Lese-Endpunkte** (nur im Modul `beitraege`, mit `beitraege.lesen`, ohne Migration). Neue Dateien `internal/api/history.go` und `internal/store/history.go`, in `server.go` nur die Routenzeile, damit B2a möglichst wenig berührt wird:
  - `GET /api/charge-history?member=&fee_type_id=&period=`: alle drei Parameter sind Pflicht, sonst `400 invalid`. Liefert `{item, charges}`: `item` ist die Zeile aus den offenen Posten für diesen Schlüssel. `charges` sind alle Posten des Schlüssels (Revisionen und Stornos, sortiert wie `GET /api/charges`), jeder mit seinen `payments`. `created_by_sub` und `retain_until` fehlen. Ein Schlüssel ohne Posten ergibt `404 not_found`.
  - `GET /api/me` bekommt zusätzlich `today` (`YYYY-MM-DD` in der Zeitzone des Vereins), damit die Oberfläche die Datumsgrenzen kennt.
  - Die Hülle in `internal/webui` sendet `Referrer-Policy: same-origin`, weil Pseudonyme in der Adresse der Seite stehen.
- **Seite Posten** `/item?member=&fee_type=&period=` (`web/beitraege/src/pages/item.tsx`):
  - Kopf mit Name (live, sonst „gelöschtes Mitglied“), Beitragsart, Abteilung, Zeitraum, Soll/Ist/Saldo und Fälligkeit. Ein gesperrtes Mitglied bekommt einen Hinweis, dass die Kasse abgewickelt, aber nicht mehr korrigiert werden kann.
  - Verlauf als Zeitleiste: Revisionen, Stornos (als solche gekennzeichnet) und Zahlungen mit Zahlart (Überweisung, bar, sonstige, Verrechnung, Erstattung), Datum und Notiz. Die Ermäßigung erscheint als Kopie am Posten (Grundbetrag, Ermäßigung, Betrag).
  - Mit `beitraege.verwalten` gibt es die Aktionen, jede in einem Dialog mit Bestätigung:
    - **Zahlung erfassen** (nur bei Saldo > 0): Betrag mit dem offenen Betrag vorausgefüllt, Zahltag (heute vorausgefüllt), Zahlart TRANSFER/CASH/OTHER, Notiz bis 200 Zeichen mit Zähler. Ziel ist `item.current_charge_id`.
    - **Storno** (an jedem Posten, der weder storniert noch selbst ein Storno ist).
    - **Korrigieren** (nur an der höchsten nicht stornierten Revision): neuer Betrag und optional Fälligkeit. Der Hinweis sagt, dass ein Storno und ein neuer Posten ohne Ermäßigung entstehen.
    - **Verrechnen** (nur bei Saldo < 0): Ziel aus `GET /api/open-items?member=&state=open` desselben Mitglieds, Betrag vorausgefüllt mit min(Guthaben, offen). Das Datum ist immer heute.
    - **Erstatten** (nur bei Saldo < 0): Betrag bis zum Guthaben, Datum.
  - Bezugsposten bei Guthaben ohne aktuellen Posten (alles storniert): Er ist die höchste Revision, die kein Storno ist.
- **Sollliste** (`charges.tsx`): Jede Zeile verlinkt auf `/item`. Der Filter „Stand“ heißt in der Oberfläche „Offene Posten / Guthaben / Alle“. Dazu kommt ein Filter Mitglied (vorhandener `member-picker`, sendet `member=`). Mit `.verwalten` hat eine offene Zeile einen Schnellknopf „Zahlung erfassen“ (derselbe Dialog).
- **Grenzen in der Oberfläche** (`lib/limits.ts` mit Tabellentest), gleich wie der Server:
  - Zahltag und Erstattung vom 2000-01-01 bis `today` + 1 Jahr.
  - Fälligkeit bei Korrektur vom 2000-01-01 bis zwei Jahre nach Ende des Zeitraums.
  - Beträge von 0,01 bis 100 000,00 €, bei der Korrektur ab 0,00 €.
  - Die Grenzen stehen als Hilfetext am Feld, ein Verstoß wird vor dem Senden am Feld gemeldet. `400 invalid` vom Server zeigt denselben Text mit den Grenzen im Dialog. Ein Zahltag nach heute braucht eine eigene Rückfrage („liegt in der Zukunft“).
- **Fehlertexte** in `lib/errors.ts`, je Code ein eigener Text: `already_cancelled`, `not_latest`, `member_held`, `is_cancellation`, `different_members`, `insufficient` (Verrechnung und Erstattung je eigener Wortlaut), `unknown_charge`. Nach jedem `409` lädt die Seite den Verlauf neu, der Dialog bleibt mit dem Text offen.
- **Kleinkram B4a:**
  - Links aus Vorschau-Hinweisen nach `/rates` und `/payers` geben `?period=` mit.
  - Die Bestätigung der Sollstellung sagt, dass sich Posten danach nur noch stornieren oder korrigieren lassen.
  - Nach `preview_changed` scrollt die neue Vorschau am Handy in den Blick.
- **Hilfe** `docs/hilfe/{de,en}/beitraege.md` mit den neuen Ankern `#zahlungen`, `#storno`, `#guthaben`, verlinkt von Dialogen und Seite. Die README des Moduls nennt Endpunkt und Seite. Version in `module.json` wird **2026.11.4** (bei Konflikt mit B2a gilt die höhere beim Merge).
- **Browserprüfung:** Abläufe `web/e2e/flows/beitraege/zahlung.spec.ts` (Zahlung, Storno, Korrektur) und `guthaben.spec.ts` (Storno nach Zahlung → Guthaben → Verrechnen, Erstatten).

## Nicht im Umfang
Einrichtungs-Assistent, `provides.setup` und Einstellungsseite (B4b-ii). Mandate, Einzug, `DEBIT`/`RETURN`, `charge_in_collection` (B5). Druck/CSV offener Posten und Abrechnung je Abteilung (B6). Mahnstufen (B7). Bankabgleich (B8). Änderungen an Schreib-Endpunkten oder am Schema. Das gemeinsame webui-Paket unter `sdk/`.

## Akzeptanzkriterien
1. `./scripts/check` ist grün: Go, `vos module validate` (2026.11.4), Typen und Vitest von `web/beitraege`, i18n-Gleichheit de/en, „no fixed colors“, kein sichtbarer Text ohne `t()`.
2. API-Test `GET /api/charge-history`, als Tabelle:
   - Schlüssel mit Revision 1, Storno, Revision 2 und Zahlungen auf beiden Revisionen liefert alle Posten mit ihren Zahlungen und `item` mit demselben Saldo wie `open-items`.
   - Ohne einen der drei Parameter oder mit ungültigem Wert: `400 invalid`. Unbekannter Schlüssel: `404`.
   - Die Antwort enthält kein `created_by_sub`.
   - Rollen-Tabelle: 401 ohne Sitzung, 403 ohne `.lesen`.
3. `GET /api/me` liefert `today` in der Zeitzone des Vereins (Test mit eingestellter Uhr kurz nach Mitternacht UTC+1). Die Hülle trägt `Referrer-Policy: same-origin` (webui-Test).
4. Vitest Zahlung:
   - Der Dialog sendet `{charge_id: current_charge_id, amount_cents, paid_on, method, note}`, `12,50` wird zu 1250.
   - Notiz über 200 Zeichen, Datum vor 2000-01-01 oder nach `today` + 1 Jahr wird vor dem Senden abgelehnt, ebenso `400 invalid` vom Server: Der Text nennt die Grenzen.
   - Nach Erfolg zeigt der Verlauf die Zahlung und der Saldo ist neu.
5. Vitest Storno/Korrektur:
   - Beide senden erst nach der Bestätigung. Ein Doppelklick ergibt genau eine Anfrage.
   - Korrektur gibt es nur an der höchsten nicht stornierten Revision, Storno an keinem Storno und keinem stornierten Posten.
   - `already_cancelled`, `not_latest`, `member_held` und `is_cancellation` zeigen ihre eigenen Texte, der Verlauf lädt neu.
6. Vitest Guthaben:
   - Verrechnen bietet nur offene Posten desselben Mitglieds an und füllt min(Guthaben, offen) vor.
   - Erstatten lässt höchstens das Guthaben zu.
   - `insufficient` und `different_members` zeigen eigene Texte.
   - Ist alles storniert, nutzen beide die höchste Revision, die kein Storno ist.
7. Vitest Rechte: Mit nur `beitraege.lesen` gibt es auf `/item` und in der Sollliste keinen Knopf für Zahlung, Storno, Korrektur, Verrechnen oder Erstatten, der Verlauf ist sichtbar. Ohne Recht erscheint „Kein Zugriff“.
8. Vitest Sollliste: Eine Zeile verlinkt auf `/item` mit dem Schlüssel. Der Mitgliederfilter sendet `member=`. Der Schnellknopf öffnet den Zahlungsdialog nur bei Saldo > 0.
9. Vitest Kleinkram B4a: Die Hinweis-Links tragen `?period=`. Der Bestätigungstext der Sollstellung erwähnt Storno/Korrektur. Nach `preview_changed` wird `scrollIntoView` an der neuen Vorschau aufgerufen.
10. `./scripts/browsercheck --module beitraege` endet mit Exit 0: Abläufe `zahlung` und `guthaben` plus die vier aus B4a, 360 px und Desktop, hell und dunkel, ohne CSP-, Konsolen-, axe- oder Überlauf-Befund.
11. `docs/hilfe/{de,en}/beitraege.md` hat die Anker `#zahlungen`, `#storno` und `#guthaben`, die Linkprüfung ist grün. Die Hilfe erklärt, warum nichts gelöscht oder geändert wird und welche Datumsgrenzen gelten.
12. Log-Test über `charge-history`: keine Pseudonyme, Beträge oder Zeiträume im `slog`. Der Service Worker cacht `/api/charge-history` nicht (Vitest `sw`).

## Sicherheit & Datenschutz
- **Rechte:** Lesen mit `beitraege.lesen`, jede Aktion mit `beitraege.verwalten`. Der Server prüft wie bisher, die Oberfläche blendet nur aus. Schreiben geht nur über die vorhandenen Endpunkte aus B1b (Origin, 64 KiB, Trigger).
- **Personenbezug:**
  - Keine neue Datenart. Namen kommen live aus dem Register und werden nie gespeichert.
  - `created_by_sub` verlässt das Modul über den neuen Endpunkt nicht (Datensparsamkeit).
  - Notizen sind frei eingegebener Text: Die Hilfe rät, dort keine Gesundheits- oder Sozialdaten einzutragen (etwa Gründe für eine Ermäßigung).
- **Pseudonyme in der Adresse:** Sie bleiben im eigenen Ursprung (`Referrer-Policy: same-origin`) und erscheinen nicht in Logs, die nur Routenmuster enthalten.
- **Belege:** Unveränderlichkeit und Fristen (R6) bleiben in der Datenbank. Die Oberfläche bietet kein Löschen und kein Bearbeiten an, nur Gegenbuchungen.
- **Modulgrenzen:** nur `beitraege`, keine Kern-Migration. Der Kern wird nur für die Namen gelesen.

## Bedienung
- Dialoge statt Assistent. Jeder Dialog hat „Abbrechen“ und vor dem Absenden eine Zusammenfassung, zum Beispiel „Zahlung 30,00 € bar am 12.11.2026 für Erika M., Grundbeitrag 2026 erfassen? Zahlungen lassen sich danach nicht ändern, nur ausgleichen.“
- Storno und Korrektur verwenden die Gefahrfarbe der Tokens.
- Am Handy sind der Verlauf als Karten und die Aktionen als volle Breite unten angeordnet.
- Jeder Text läuft über i18n (de, en). Beträge und Daten werden nach Sprache formatiert.
- Leerer Verlauf: „Noch keine Zahlung“.

## Vorbild
- **OpenJVerein:** Istbuchung einer Sollbuchung zuordnen, Sollbuchung mit Buchungen darunter.
- **Technisch:** die eigenen B4a-Dialoge (`form-dialog`, `confirm-dialog`, `money.ts`).

## Später
- B4b-ii: Einrichtungs-Assistent und Einstellungen.
- Sammelerfassung mehrerer Zahlungen (Kontoauszug abtippen), vorbereitet für B8.
- Verrechnung über Mitglieder hinweg (gleicher Zahler).
- Druck/CSV der offenen Posten (B6).
- Anzeige, wer gebucht hat (Name zum `created_by_sub`) für die Kassenprüfung.
