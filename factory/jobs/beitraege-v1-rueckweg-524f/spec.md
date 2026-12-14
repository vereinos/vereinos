# Beiträge V1-1: Rückweg departments/memberships/register und Mitglieds-Pseudonym

## Ziel
Das Modul Beiträge (B1a ff.) und andere Fachmodule brauchen Abteilungen, Beitragsarten, Zugehörigkeiten und das Register auch für Mitglieder ohne Konto. Heute kennen Module nur Konten (`sub`). Danach liefert der Kern das über den Rückweg, mit einem eigenen Pseudonym je Modul. Damit kein Name ohne vollständige Löschung abfließt, gibt V1-1 nur `core.departments.read` frei. Die beiden personenbezogenen Berechtigungen schaltet erst V1-2 zusammen mit `subject_kind=member` frei (Konzept Beiträge Abschnitt 3, 10; Vereinsstruktur Abschnitt 5, E9).

## Umfang
- **Teilung:** Das Feature hat zusammen mehr als 12 AK und wird darum wie in Konzept Abschnitt 10 geteilt: das hier ist V1-1, V1-2 steht unter „Später“.
- **Pseudonym** in `core/internal/oidc` als `Provider.MemberPseudonym(moduleID, memberID string) string`, neben `Subject`: `k = deriveKey(core.key, "vereinos member pseudonym v1")` einmal beim Start, `base64url(HMAC-SHA256(k, module_id ‖ 0x00 ‖ member_id))` ohne Padding (43 Zeichen). Es gibt keine Zuordnungstabelle. `deriveKey` bleibt privat in `oidc` und wird nicht verschoben, weil V3a es parallel nutzt.
- **Neues Paket `core/internal/structdir`** mit drei Handlern, nach dem Muster von `memberdir`/`roledir`: nur über den Rückweg, Secret des OIDC-Clients, Rechte aus dem gespeicherten Manifest, kein Prüfprotokoll je Abruf, `Cache-Control: no-store`, ETag/304, HEAD. Verdrahtet in `core/cmd/vos-core/structdir_wiring.go`.
  - `GET /api/v1/module/departments` (`core.departments.read`) liefert `{"departments":[{id,parent_id,key,name}],"fee_types":[{id,department_id,key,name}]}`, sortiert nach `id`.
  - `GET /api/v1/module/memberships?department=&cursor=` (`core.memberships.read`) liefert je Zugehörigkeit `member`, `department_id`, `fee_type_id`, `started_on` und `ended_on`. `ended_on` ist das wirksame Ende, also `min(ended_on, members.left_on)`. Die Reihenfolge ist `(member, department_id, started_on)`, je Seite 1 000 Einträge, dazu `next` (Cursor oder `null`). Eine unbekannte Abteilung ergibt `404 not_found`.
  - `GET /api/v1/module/register?cursor=` (`core.register.read`) liefert je Mitglied `member`, `given_name`, `family_name`, `joined_on`, `left_on`, `member_number` (K4, Migration 0045, sonst `null`) und `sub`. `sub` ist das paarweise Subject des verknüpften Kontos, sonst `null`. Die Reihenfolge ist `member`, je Seite 1 000 Einträge. Enthalten sind alle Zeilen von `members`, also die aktiven Mitglieder und die ausgetretenen innerhalb der Kern-Frist.
  - **Cursor:** base64url aus dem letzten Sortierschlüssel. Er enthält nur Pseudonym, Abteilungs-ID und Datum, nie eine Mitglieds- oder Konto-ID. Ein ungültiger Cursor ergibt `400 invalid`.
- `moduledir.Authorize` bekommt eine Liste erlaubter Query-Parameter. Unbekannte oder doppelte Parameter ergeben `400`. Ohne Liste bleibt es wie heute, also gilt für `memberdir`/`roledir` weiter „keine Query“.
- **Verträge:** `sdk/contracts/vos-departments.v1.json`, `vos-memberships.v1.json` und `vos-register.v1.json`. Die Antworten werden im Test dagegen geprüft. `sdk/kern-erreichen.md` bekommt drei Abschnitte; bei memberships und register steht „ab V1-2 erteilbar“.
- **Manifest:** `core.departments.read` kommt ins Schema-Enum und in die Kern-Prüfung, außerdem in `web/app/src/lib/modules.ts` mit Bezeichnung de/en im Installationsdialog („Abteilungen und Beitragsarten lesen“). Die Konstanten `core.memberships.read` und `core.register.read` gibt es nur im Kern. Sie stehen **nicht** im Schema, darum lehnt jede Manifest-Prüfung sie ab.
- **Migration:** keine. Die Reservierung 0048 geht zurück oder an V1-2 (`erasure_parts.subject_kind`).

## Nicht im Umfang
- `subject_kind=member` in `/vos/erase` und `/vos/export`, Auslöser, Vertragsanmeldung im Manifest und Freigabe von `core.memberships.read`/`core.register.read` (das ist V1-2)
- `since`-Filter, Unterabteilungen im Filter, E-Mail und Anschrift im Register (E9, das kommt mit B7)
- `scopes?sub=` (4b/4-ii), Modul-Datenschlüssel (V3a), Rundmail (K5-ii)
- Rotation von `core.key`

## Akzeptanzkriterien
1. `MemberPseudonym` ist ein Tabellentest mit festem Schlüssel und Golden-Werten. Das Ergebnis ist deterministisch, hat 43 Zeichen base64url und ist für verschiedene Modul-IDs verschieden. Für dieselbe ID-Zeichenkette ist es ≠ `Subject(module, id)`. Mit anderem `core.key` ergibt sich ein anderer Wert. `("ab","c")` und `("a","bc")` ergeben verschiedene Werte (Trennbyte).
2. Alle drei Pfade geben `404` ohne Rückweg, `405` für POST, `401` bei falschem Secret, `403` ohne die Berechtigung und `400` bei unbekanntem oder doppeltem Parameter zurück. Die bestehenden Tests von `memberdir`/`roledir` bleiben unverändert grün.
3. `departments` liefert den Baum und die Beitragsarten wie im Umfang beschrieben. Eine zweite Anfrage mit `If-None-Match` ergibt `304`. Die Antwort besteht `vos-departments.v1.json`.
4. `memberships` liefert die Felder wie im Umfang beschrieben. Ist der Austritt früher als `ended_on` oder ist `ended_on` leer, wird der Austritt geliefert. Ein gelöschtes Mitglied fehlt. `department=<id>` filtert genau diese Abteilung, eine unbekannte ID ergibt `404`.
5. Das Register liefert genau die Schlüssel `member`, `given_name`, `family_name`, `joined_on`, `left_on`, `member_number` und `sub`. Der Test setzt beim Mitglied E-Mail, Telefon, Anschrift und Geburtsdatum, und keiner dieser Werte steht in der Antwort. `sub` ist nur bei einem verknüpften Konto gesetzt und gleicht dann `Subject(module, account)`.
6. Seitenweise Abfrage mit 2 500 Mitgliedern und je zwei Zugehörigkeiten: Über alle Seiten bis `next: null` ist jeder Eintrag genau einmal da. Die Seiten sind sortiert. Der dekodierte Cursor enthält keine Mitglieds- oder Konto-ID. Ein manipulierter Cursor ergibt `400`.
7. Für dasselbe Modul ist das Pseudonym eines Mitglieds in `memberships` und `register` gleich, für ein zweites Modul verschieden.
8. Ein Log-Test fängt `slog` ab: Es steht kein Pseudonym, Name, `sub`, keine Mitglieds-ID und kein Cursor darin, nur Modul, Grund, Anzahl und Status.
9. `vos module validate` akzeptiert ein Manifest mit `core.departments.read`. Mit `core.memberships.read` oder `core.register.read` lehnt es ab, und `./scripts/check` (Manifest-Prüfung) bestätigt das mit Testdaten in `sdk/testdata`.
10. Der Installationsdialog zeigt `core.departments.read` mit Text de/en. Der vitest für `modules.ts` und die Locales ist grün.
11. Antworten von `memberships` und `register` bestehen ihre Verträge. `sdk/kern-erreichen.md` beschreibt alle drei Pfade, und `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Personenbezogen sind `memberships` und `register`. Sie sind in V1-1 nicht erteilbar (AK 9), es fließt also nichts ab, bevor V1-2 Löschung und Auskunft für Mitglieder liefert. Mit der Freigabe ergänzt V1-2 `docs/datenschutz/` und das Verzeichnis (`records.go`).
- Pseudonym-Schlüssel sind getrennt vom `sub`-Schlüssel, damit Pseudonym und `sub` nie übereinstimmen. Je Modul gibt es eigene Werte, daher ist kein Abgleich zwischen Modulen möglich. Der Kern speichert nichts.
- Module sehen keine Mitglieds- oder Konto-ID und keine Kontaktdaten. Abteilungs- und Beitragsart-IDs sind nicht personenbezogen.
- Modulgrenze: Module lesen nur über den Rückweg mit dem OIDC-Secret. Es gibt keinen Zugriff auf Kern-Pakete.

## Vorbild
OIDC Pairwise Subject Identifier (OpenID Connect Core 8.1), wie das vorhandene `sub`; Zahler- und Abteilungsmodell aus OpenJVerein. Rückweg-Muster von `memberdir`/`helperdir` (ETag, Logs ohne Kennungen).

## Später
- **V1-2** (Migration 0048, ≤ 12 AK): `subject_kind=member` additiv in `vos-erase.v1`/`vos-export.v1` (Vorgabe `account`). Anmeldung des Vertrags im Manifest, danach Freigabe von `core.memberships.read`/`core.register.read` im Schema, im Dialog (register hervorgehoben) und in `docs/datenschutz/`. `erasure_parts.subject_kind` und Teile je Modul mit diesen Berechtigungen, auch für entzogene oder entfernte Module mit Daten. Bei einem Mitglied mit Konto laufen beide Teile (`sub` und Pseudonym).
- Folgende Auslöser kommen mit V1-2: Antrag (`EraseNow`), Fristlauf (`eraseHooks`), `vos members erase` und `replayErasures`. Bei `replayErasures` muss ein schon gelöschtes Mitglied trotzdem eingereiht werden, weil sich das Pseudonym ohne Zeile berechnen lässt; heute wird es nur verworfen. Die Auskunft (`dataexport`) für Mitglieder ohne Konto ruft die Module dann mit dem Pseudonym auf, und `vosconform`/`conformtest` prüfen `subject_kind`.
- `since`-Filter für `memberships`. E-Mail im Register mit eigener Zustimmung (E9, B7).
