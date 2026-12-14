# Finanzen F4d-vi: Vier-Augen für Kontoänderungen

## Entscheidungen (nachträglich prüfen)
1. **Maßstab je Feld:** Kann die Änderung allein Geld der Kontrolle entziehen, einen Bestand verschwinden lassen oder Sicht und Zuständigkeit auf Geld verschieben?

| Route / Feld | Unter Vier-Augen | Begründung |
|---|---|---|
| `POST /api/accounts` Anlegen, **jede Art** (BANK und CASH) | Freigabe | Neuer Ort für Geld. Die Umgehung aus dem Review klappt auch mit einem „Bank“-Konto, auf das Bargeld umgebucht wird. Kommt selten vor. |
| `PATCH active: true → false` Deaktivieren, jede Art, mit jedem Bestand | Freigabe | Konto fällt aus Buchung, Zählung und Zähl-Erinnerung. Eine Regel „nur bei Bestand ≠ 0“ wäre schwerer zu erklären und hätte Randfälle (mehrere offene Jahre). |
| `PATCH cash_mode` Kassenart LEDGER ↔ OPEN_TILL | Freigabe | Ändert, wie eine Zähldifferenz wirkt: Bei offener Ladenkasse wird ein Plus zur Einnahme. Das würde auch die künftige Kontrolle der Differenz (F4d-vii) umgehen. |
| `PUT …/sub-cash` Teilkassen-Zuordnung | Freigabe | Verschiebt Zuständigkeit und Sicht auf die Kasse. |
| `PUT …/opening/{year}` Anfangsbestand von Hand | Freigabe | Setzt einen Bestand ohne Buchung, kann ihn also verschwinden lassen (nur möglich, solange das Jahr ohne Buchung und Zählung ist). |
| `PATCH active: false → true` Reaktivieren | frei | Holt das Konto zurück unter Kontrolle, bewegt kein Geld. |
| `PATCH name`, `default_area`, `iban_last4` | frei | Nur Anzeige bzw. Vorschlag für neue Buchungen. Jede Buchung trägt ihren Bereich selbst. |
| Kürzel, Art (`code`, `kind`) | – | Sind schon heute unveränderlich (R1-c). Eine Sortierung gibt es nicht, sortiert wird nach Kürzel. |
| `POST /api/festkassen`, `…/close` | bleibt | OPEN_CASH_BOX / CLOSE_CASH_BOX aus F4d-viii |

2. **Eine neue Aktion `ACCOUNT_CHANGE`** für alle fünf Fälle. `object_id` ist das **Kürzel**: Es ist eindeutig und unveränderlich, gibt es schon vor dem Anlegen und reicht für die Benachrichtigung. Folge: je Konto höchstens eine offene Kontoänderung (`409 approval_pending`). Das Anlegen einer Kasse fällt nicht unter OPEN_CASH_BOX, weil dessen Payload Umbuchung und OPEN_TILL fest enthält.
3. **Payload** kanonisch (feste Feldfolge): `{"action","code","account_id","field","year","before","after","balance_cents"}` mit `field` ∈ `CREATE|ACTIVE|CASH_MODE|SUB_CASH|OPENING`. Nicht genutzte Felder sind `null`.
   - CREATE: `after` = validierte Kontoangaben.
   - ACTIVE: `balance_cents` = Endbestand im jüngsten Geschäftsjahr (wie `balances`).
   - SUB_CASH: `before`/`after` = sortierte Listen `{"role_id","name"}`. Die Namen kommen beim Antrag vom Kern, damit auch `bestaetigen` ohne `/api/roles` sieht, worüber es entscheidet.
   - OPENING: `year`, `before` = Betrag oder `null`.
4. **Prüfwert** = `before` (bei ACTIVE zusätzlich `balance_cents`). Weicht der aktuelle Stand beim Bestätigen ab, gibt es `409 account_changed`, und die Freigabe bleibt offen.
5. **Bestätigen:** `bestaetigen` **oder** `einrichten` (wer es selbst dürfte, wie FOUR_EYES_OFF). Die Teilkasse sieht ACCOUNT_CHANGE nie.
6. **Gemischter PATCH:** Bei eingeschaltetem Schalter darf ein PATCH, der ein freigabepflichtiges Feld wirksam ändert, nichts anderes wirksam ändern. Sonst `400 invalid` mit Feld `patch`. Die Oberfläche schickt freie Felder zuerst und den Antrag getrennt. Eine Änderung ohne Wirkung (z. B. `active:false` an einem inaktiven Konto) bleibt wie heute ohne Antrag.
7. Deaktivieren einer Kasse mit Bestand bleibt erlaubt (wie ohne Vier-Augen). Dialog und Karte zeigen den Bestand und raten zu „Kasse schließen“.
8. Rollen werden beim Bestätigen nicht erneut beim Kern geprüft. Eine inzwischen gelöschte Rolle wirkt wie heute als „gibt es nicht mehr“.
9. Nach bestätigter SUB_CASH geht die bestehende Nachricht `finanzen.scope` wie bisher.

## Ziel
Mit eingeschaltetem Vier-Augen-Prinzip umgeht eine Person mit Einrichten heute die Kontrolle für Festkassen (Security-Review F4d-viii, Befund 1). Sie legt ein Konto direkt an und bucht Geld hinein, deaktiviert eine Kasse samt Bestand oder ändert Kassenart, Teilkasse oder Anfangsbestand allein. Danach werden diese Änderungen zum Antrag, der erst mit einer zweiten Person wirkt. Ist der Schalter aus, ändert sich nichts.

## Umfang
- **Voraussetzung:** F4d-viii ist auf main. Vor dem Bau main in den Branch holen.
- **Migration 0023** `0023_approvals_account_change.sql`: `approvals` wird umgebaut wie in 0021 (Spalten, Indizes und Trigger wörtlich). Neue Aktion `ACCOUNT_CHANGE` mit `object_id` nach dem CHECK von `accounts.code`, `$.code IS object_id`, `$.field` in der Liste. Fehlt 0022 (F8-iii) im Branch, wird lückenlos nummeriert und beim Merge umbenannt (wie F4d-viii, Test findet sie über `*_approvals_account_change.sql`).
- **Store** (`accounts.go`, `subcash.go`, `approvals.go`):
  - `CreateAccount`, `PatchAccount`, `SetSubCash` und `SetOpening` lesen `four_eyes` in ihrer Transaktion. Ist der Schalter an und das Feld nach Tabelle freigabepflichtig, liefern sie `ErrFourEyes`.
  - Neu ist `RequestAccountChange(field, …)`. Sie prüft wie der sofortige Weg, per Probelauf in einem `SAVEPOINT` (wie `dryRun`), mit denselben Fehlern (`invalid`, `code_exists`, `too_many_accounts`, `opening_locked`, `opening_carried`, `year_closed`, `not_found`). Danach folgt `insertApproval`.
  - `ConfirmApproval` bekommt einen Zweig: zuerst der Prüfwert, dann die Wirkung über die herausgezogene Tx-Funktion, im Namen der anfragenden Person. `ErrAccountChanged` ist neu.
- **API:** Die vier Routen antworten bei `ErrFourEyes` `202 {"approval","notified"}` (Helfer `requested`). `putSubCash` gibt die Rollennamen an den Store. `mayDecide`, `may_decide.json` und `lib/rights.ts` bekommen die Zeile aus Entscheidung 5. Neu ist `409 account_changed`. `/vos/records` wird ergänzt.
- **Benachrichtigung** `approvalnotice`: ein Text de/en, nur mit dem Kürzel („Eine Änderung am Konto K2 wartet auf Freigabe.“).
- **Oberfläche** (`web/finanzen`):
  - `account-dialog.tsx`, `sub-cash-dialog.tsx`, `opening-dialog.tsx` und `accounts.tsx` zeigen bei `me.four_eyes` einen Hinweis und die Knöpfe „… beantragen“. Nach `202` kommt die Wartemeldung mit Link „Zu den Freigaben“ wie in F4d-viii. Die Liste ändert sich nicht. Die Erst-Einrichtung (`setup-page.tsx`) nutzt dieselbe Meldung.
  - `approvals.tsx` bekommt eine Karte „Konto {code}: {Feld}“ mit „vorher → nachher“ (Rollen mit Namen, Beträge als Euro, bei ACTIVE der Bestand). Der Bestätigungsdialog zeigt dasselbe.
  - `lib/errors.ts` Kontext `approvalAccount`: `account_changed` mit dem Rat „zurückziehen und neu beantragen“.
  - `four-eyes-card.tsx` bekommt die Zeile „Kontoänderungen“.
- **Doku:**
  - `docs/finanzen-verfahren.md` Abschnitt 16 (Aktionen, Routen, Tabelle der Felder), Änderungsverzeichnis.
  - `docs/datenschutz/finanzen.md`.
  - Hilfe `finanzen-freigaben.md`, `finanzen-einrichten.md`, `finanzen-festkasse.md` (de/en). Der Satz „Noch nicht geschützt …“ und „andere Kontoänderungen noch nicht betroffen“ werden ersetzt durch eine ehrliche Liste: unter Vier-Augen stehen Storno, Abschluss, Festkasse, Ausschalten und die fünf Kontoänderungen. **Nicht** darunter: Buchungen, Zählungen samt Differenz, Name/Bereich/IBAN-Ziffern, Reaktivieren, Kategorien, Kostenstellen, Haushalt, übrige Einstellungen (auch die Rolle für Benachrichtigungen).
  - finanzen **2026.11.57** in `module.json` (nur Version) und README.

## Nicht im Umfang
Vier-Augen für Buchungen, Zählungsdifferenz (F4d-vii), Kategorien, Kostenstellen, Einstellungen. Neue Rechte, neue Benachrichtigungsart, Sperre anderer Aktionen während eines offenen Antrags.

## Akzeptanzkriterien
1. Migration 0023 übernimmt alle bisherigen Zeilen und Trigger unverändert. Eine ACCOUNT_CHANGE-Zeile mit `$.code` ≠ `object_id` oder unbekanntem `field` scheitert am CHECK. `TestSchema` ist angepasst.
2. Mit `four_eyes = 0` verhalten sich alle vier Routen wie bisher, und es entsteht keine Freigabe. Die bestehenden Tests bleiben unverändert grün.
3. Mit Schalter an liefert `POST /api/accounts` (BANK und CASH) `202`. Es entsteht kein Konto und keine Protokollzeile außer `APPROVAL/REQUESTED`. `code_exists`, `too_many_accounts` und `invalid` kommen sofort. Ein zweiter Antrag mit demselben Kürzel ergibt `409 approval_pending`. Nach der Bestätigung durch ein anderes Konto gibt es das Konto mit `created_by_sub` der anfragenden Person.
4. Mit Schalter an liefert `PATCH {"active":false}` `202`, das Konto bleibt aktiv, die Payload enthält `balance_cents`. Bucht jemand vor der Bestätigung oder deaktiviert das Konto anders (z. B. CLOSE_CASH_BOX), gibt es `409 account_changed` und die Freigabe bleibt PENDING. `PATCH {"active":true}`, `name`, `default_area` und `iban_last4` wirken sofort.
5. `PATCH cash_mode` mit Schalter an: `202`. Nach Bestätigung ist die Kassenart geändert und `ACCOUNT_CHANGED/UPDATED` steht auf der anfragenden Person. Ein PATCH mit `cash_mode` und `name` zusammen ergibt `400 invalid` (`patch`), ohne jede Änderung.
6. `PUT …/sub-cash` mit Schalter an: `202`, die Payload trägt Rollen mit Namen, und die Zuordnung bleibt unverändert. Nach der Bestätigung gelten die neuen Rollen, `SCOPE_CHANGED` ist geschrieben und `finanzen.scope` gesendet. Wurde die Zuordnung zwischendurch anders geändert, gibt es `409 account_changed`.
7. `PUT …/opening/{year}` mit Schalter an: `202`. `opening_locked`, `opening_carried` und `year_closed` kommen sofort. Kommt bis zur Bestätigung eine Buchung dazu, gibt es `opening_locked`, und die Freigabe bleibt PENDING (Tabellentest Zustand vorher und nachher).
8. Rechte (Tabellentest `mayDecide` und Routen): Bestätigen und Ablehnen dürfen `bestaetigen` allein und `einrichten` allein. `buchen` und `abschliessen` allein bekommen `403` bzw. `404`. Eine Teilkasse sieht ACCOUNT_CHANGE nicht. `same_person`, `payload_mismatch`, `expired` (7 Tage), `approval_closed` und Zurückziehen gelten.
9. Genau eine Nachricht `finanzen.approval` nennt nur das Kürzel, ohne Namen, Betrag, Rolle oder `sub`. `/vos/export`, `/vos/erase` und `/vos/records` decken die neue Aktion ab. Logs enthalten keine Payload.
10. Oberfläche (vitest, Fake-Server): Alle vier Dialoge zeigen bei `four_eyes` Hinweis, „… beantragen“ und nach `202` die Wartemeldung. Der Kontodialog trennt freie Felder und Antrag (Entscheidung 6). Die Karte zeigt „vorher → nachher“ je Feld. `account_changed` hat einen eigenen Text. Alle Texte gibt es in de und en (`i18n.test.tsx`, `no-fixed-colors.test.ts`).
11. Browserablauf in `freigaben.spec.ts` (Sperre `finanzen-vier-augen`): Anna beantragt das Deaktivieren einer Kasse, Ole bestätigt. Anna beantragt eine neue Kasse, Ole bestätigt. `./scripts/browsercheck --module finanzen` endet mit Exit 0.
12. Verfahrens- und Datenschutzdoku, Hilfe (je Seite ≤ 60 Zeilen, ehrliche Liste aus „Umfang“) und Version 2026.11.57 sind angepasst. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Bindung an den Inhalt wie in F4d-i/viii: Die Wirkung liest nur die gespeicherte Payload, `account_id` wird gegen das Kürzel geprüft. `same_person` wird im Modul und per CHECK geprüft. Der Prüfwert verhindert, dass ein anderer Stand wirkt als der gezeigte.
- Keine neuen Rechte. Beantragen erfordert unverändert `einrichten`. Die Teilkasse ist ausgeschlossen.
- Payload: Kontodaten, Beträge und Rollen-ID/-Name, also Daten des Vereins ohne Personenbezug. `bestaetigen` sieht damit erstmals Rollennamen einer Teilkasse. Das ist dieselbe Klasse wie Kassennamen und gehört zum Zweck der Kontrolle (lit. f). Frist 1 Jahr ab Antrag. Der dauerhafte Nachweis liegt in `audit_log`.
- Nur Tabellen des Moduls, kein neuer Kernzugriff außer dem bestehenden Lesen der Rollen.

## Bedienung
Kein Assistent, nur bestehende Dialoge und Karten (kein „Später“/„Jetzt nicht“). Texte über i18n de + en, Material-3-Tokens, 360 px zuerst. Knöpfe mindestens 48 px. Antrags-Knöpfe nicht rot, auch nicht „Deaktivieren beantragen“.

## Vorbild
Eigenes Muster aus F4d-viii (Probelauf im SAVEPOINT, Prüfwert, 202-Helfer) und F4d-ii. hitobito und OpenJVerein kennen keine Vier-Augen-Freigabe für Stammdaten. Übernommen ist nur die Idee „Feld alt → neu“ aus dem Änderungsprotokoll von hitobito (PaperTrail).

## Später
- `- [ ] Finanzen Kleinkram (aus F4d-vi): Einrichten → Konten kennzeichnet ein Konto mit offener Kontoänderung („Änderung wartet auf Freigabe“) und führt zur Freigabe (≤ 4 AK)`
- `- [ ] Finanzen F4d-ix: Vier-Augen für die Rolle für Benachrichtigungen (notify_role), denn ihr Wechsel kann Freigabe-Nachrichten ins Leere schicken (≤ 6 AK)`
