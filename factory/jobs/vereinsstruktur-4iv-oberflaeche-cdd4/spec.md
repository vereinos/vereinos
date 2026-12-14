# Vereinsstruktur Teil 4-iv: Oberfläche zum Schreiben im Geltungsbereich

## Ziel
Seit 4-iii darf eine Abteilungsleitung mit `core.members.write` im Bereich Mitglieder und Zugehörigkeiten ihres Bereichs anlegen und ändern, allerdings nur über API und `vos`. In der Oberfläche sieht sie ihre Mitglieder nur lesend, und der Vergabe-Dialog sagt sogar „Ändern geht für Abteilungen noch nicht“. Nach diesem Job legt sie in der Oberfläche Mitglieder mit Pflichtabteilung an, ändert Mitglieder, die ganz in ihrem Bereich liegen, und pflegt deren Zugehörigkeiten. Wer vereinsweit einlädt, erfährt, wenn eine Abteilungsleitung die E-Mail-Adresse zuletzt gesetzt hat.

## Umfang
- **Annahmen:**
  - „Schreibt im Bereich“ heißt `scopeOf(grants, core.members.write)` ist nicht leer. Die Abteilungsauswahl bietet nur Abteilungen dieser Liste an, aus `GET /api/v1/departments` mit Beitragsarten. Lese- und Schreibbereich können verschieden sein, der Kern prüft ohnehin.
  - Ein Assistent ist nicht nötig, weil „Neues Mitglied“ ein Schritt bleibt. „Später“/„Jetzt nicht“ entfallen.
- **Kleine API-Ergänzungen, keine Migration:**
  1. `GET /api/v1/members/{id}` liefert für Aufrufende, die nur im Bereich schreiben, `"editable": bool`. Wahr ist es nur, wenn das Mitglied laut `MemberScope` „nur im Bereich“ ist und kein Konto hat. Es ist dieselbe Prüfung wie `mayChange` und teilt sich mit ihr eine Hilfsfunktion. Vereinsweit und nur lesend fehlt das Feld. Das Feld verrät nichts, was ein `PATCH` mit `403` nicht auch verrät.
  2. `members.CreateIn`/`UpdateIn` schreiben bei einem Bereich ≠ `All` zusätzlich `"scope":"department"` in die Details von `member.create`/`member.update`.
  3. `GET /api/v1/accounts/invites/mail?member_id=` liefert zusätzlich `"address_from_scope": bool`. Wahr ist es, wenn der **jüngste** Prüfprotokoll-Eintrag dieses Mitglieds mit `email` in `fields` (`member.create`/`member.update`) die Markierung trägt. Gelesen wird über `audit.Log` (z. B. `List` mit Ziel `member`), als Callback in `auth`/`invitemail` verdrahtet. Es gibt keinen neuen Tabellenzugriff außerhalb von `audit`. Ist der Eintrag durch die Frist des Prüfprotokolls schon gelöscht, ist der Wert `false`.
- **`web/app/src/pages/members.tsx`:** Der Knopf „Neues Mitglied“ erscheint auch, wenn jemand im Bereich schreibt (`hasRightSomewhere`).
- **`web/app/src/app.tsx`:** Die Route `/mitglieder/neu` bekommt `RequireRight anyOf=[core.members.write] somewhere`. Bisher stand dort `members.read`, das war ein Fehler.
- **`pages/member-new.tsx`:**
  - Die Abteilung wird **in derselben Anfrage** gesendet (`department_id`, `fee_type_id` in `POST /members`, eine Transaktion), auch vereinsweit. Der Weg über eine zweite Anfrage und der Hinweis `departmentFailed` fallen weg.
  - Im Bereich ist die Abteilung ein Pflichtfeld. Es gibt nur Abteilungen des Schreibbereichs, und bei genau einer ist sie vorausgewählt. `nextMemberNumber` wird nicht aufgerufen, die Mitgliedsnummer bleibt leer und lässt sich frei eintragen.
  - Die Fehler `fields.department_id = required|unknown` und `fee_type_id = unknown|other_department` erscheinen am Feld.
- **`pages/member-edit.tsx`:**
  - Wer im Bereich schreibt und `editable` bekommt, sieht `MemberForm` und `MemberDepartmentsSection` mit Schreibknöpfen. Gruppen, Austritt, Zugang/Einladung, Zustellung, Auskunft und Löschung erscheinen nicht und werden nicht geladen.
  - Bei `editable=false` bleibt es bei der Leseansicht mit dem Satz „Ändern kann hier nur jemand mit dem Recht für den ganzen Verein.“ ohne Grund.
  - Ein `403` beim Speichern (Wettlauf) zeigt denselben Satz. `403` mit `core.members.birthdate` bekommt einen eigenen Text zum Eintrittsdatum.
- **`components/member-departments.tsx`:** Das Schreibrecht kommt aus `hasRightSomewhere(core.members.write)`, die Abteilungsauswahl ist auf den Schreibbereich begrenzt.
- **`components/account-roles.tsx`:** Der Hinweis `roles.assign.writeLater` wird durch einen zutreffenden Text ersetzt: Mit „Mitglieder ändern“ legt die Person Mitglieder ihrer Abteilungen an und ändert sie, aber keine Mitglieder mit Konto oder mit weiterer Abteilung.
- **`components/invite-dialog.tsx`** (Aufrufer: `AccessSection` in member-edit): Bei `address_from_scope` steht ein Hinweis im Schritt „ask“ („Die E-Mail-Adresse hat zuletzt eine Abteilungsleitung eingetragen. Prüfe sie, bevor du den Link schickst.“). Der Haken „per E-Mail senden“ ist dann vorab **aus**.
- **i18n:** Alle neuen Texte stehen in `web/app/src/locales/de.json` und `en.json`.
- **Hilfe:**
  - `docs/hilfe/de|en/abteilungen.md` bekommt den Abschnitt `#abteilungsleitung`: was im Bereich geht, was nicht, und warum ein Mitglied nicht änderbar ist (allgemein formuliert). Ein `HelpLink` dorthin steht auf „Neues Mitglied“ im Bereich und in der Leseansicht.
  - `docs/rollen.md` Schritt 3: „in der Oberfläche noch nicht“ wird entfernt.
- **Browserprüfung:**
  - `web/e2e/flows/core/abteilungsleitung.spec.ts` wird erweitert: Die Bereichsrolle bekommt `read`+`write`. Die Abteilungsleitung legt ein Mitglied in „Fußball / Jugend“ an und ändert es. Ein Mitglied mit Tennis-Zugehörigkeit ist nicht änderbar.
  - `einladung.spec.ts` prüft den Hinweis.
  - `docs/browserpruefung.md` wird ergänzt.

## Nicht im Umfang
- `next-number` im Bereich.
- Austritt, Gruppen, Import und Export im Bereich.
- Lockerung für beendete Zugehörigkeiten außerhalb des Bereichs.
- Anzeige des Prüfprotokolls in der Oberfläche.
- Module und SDK (4b), Rundmail.

## Akzeptanzkriterien
Testaufbau wie 4-iii: Konto L hat `core.members.read`+`write` auf „Fußball“ (mit „Fußball / Jugend“), daneben gibt es „Tennis“.
1. **API editable (Go-Test):** `GET /members/{id}` von L ergibt:
   - Mitglied nur in Fußball: `editable:true`.
   - Mit beendeter Tennis-Zugehörigkeit: `false`.
   - Mit Konto: `false`.
   Vereinsweit und für ein Konto nur mit Bereichs-`read` fehlt das Feld.
2. **API Markierung (Go-Test):**
   - `member.create`/`update` von L tragen `scope=department`, vereinsweite Schreibvorgänge nicht.
   - `invites/mail` ergibt `address_from_scope:true`, wenn L `email` zuletzt gesetzt hat. Hat danach ein Admin die Adresse geändert, ist es `false`. Änderte L nur andere Felder, bleibt der Wert wie vorher.
3. **Liste und Route (vitest):**
   - L sieht „Neues Mitglied“, und `/mitglieder/neu` öffnet sich.
   - Ein Konto nur mit Bereichs-`read` sieht den Knopf nicht und bekommt auf der Route `Forbidden`.
   - Ein Konto nur mit vereinsweitem `read` bekommt ebenfalls `Forbidden`.
4. **Neues Mitglied im Bereich (vitest):**
   - Die Auswahl zeigt nur Abteilungen des Schreibbereichs, ohne Abteilung wird nicht gesendet (Feldfehler), und `next-number` wird nicht abgefragt.
   - Gespeichert wird mit **einem** `POST /members` samt `department_id`/`fee_type_id`.
   - `400 department_id=unknown` erscheint am Feld.
5. **Neues Mitglied vereinsweit (vitest):** Die Abteilung bleibt optional und geht im selben `POST` mit. Es gibt keine zweite Anfrage `POST …/departments` mehr.
6. **Bearbeiten im Bereich (vitest):**
   - Bei `editable:true` sendet das Formular `PATCH` mit nur den geänderten Feldern. Gruppen, Austritt, Zugang, Zustellung, Auskunft und Löschung erscheinen nicht und werden nicht angefragt (Liste der Anfragen geprüft).
   - Bei `editable:false` gibt es keine Eingabefelder, und der Satz ohne Grund steht da.
   - `403 forbidden` beim Speichern zeigt denselben Satz, `403` mit `core.members.birthdate` den Text zum Eintrittsdatum.
7. **Zugehörigkeiten im Bereich (vitest):** L kann hinzufügen, ändern, beenden und die Beitragsart wechseln. Die Auswahl zeigt nur Abteilungen des Schreibbereichs. Ein Konto nur mit Bereichs-`read` sieht keine Schreibknöpfe.
8. **Vergabe-Dialog (vitest):** `writeLater` gibt es nicht mehr, der neue Text erscheint bei Rollen mit `core.members.write` und Bereich (de und en).
9. **Einladungsdialog (vitest):**
   - Bei `address_from_scope:true` erscheinen Hinweis und Haken aus.
   - Bei `false` oder fehlendem Feld (älterer Kern) bleibt alles wie bisher.
10. **Hilfe:**
    - `docs/hilfe/de|en/abteilungen.md` hat den Abschnitt `#abteilungsleitung`, und `HelpLink` zeigt darauf.
    - `hilfe_test.go` und `translations_test.go` sind grün.
    - `docs/rollen.md` ist aktualisiert.
11. **Browserprüfung:** `./scripts/browsercheck --core --flow core/abteilungsleitung` und `--flow core/einladung` laufen grün: 360 px und Desktop, hell und dunkel, CSP, Konsole, axe. Der Ablauf aus Umfang ist enthalten, und `docs/browserpruefung.md` nennt ihn.
12. `./scripts/check` ist grün (Go, vitest, Typen). Es gibt keine festen Farben (`no-fixed-colors.test.ts`), und jeder neue Text steht in de und en.

## Sicherheit & Datenschutz
- Die Oberfläche schützt nichts, alle Prüfungen bleiben im Kern (4-iii). Was die Oberfläche ausblendet, ist Bequemlichkeit, keine Sperre.
- `editable` und das `403` nennen keinen Grund. Die Oberfläche sagt nie „Konto“ oder „andere Abteilung“ für ein bestimmtes Mitglied, so bleiben Zugehörigkeiten außerhalb verborgen (Art. 9, z. B. Rehasport). Die Hilfe beschreibt die Fälle nur allgemein.
- `address_from_scope` bekommt nur, wer `core.accounts.invite` vereinsweit hat, wie den bisherigen Endpunkt. Die Antwort enthält keine Adresse und keine Akteurs-ID.
- Die Markierung im Prüfprotokoll ist keine neue Datenart und hat dieselbe Frist wie die Einträge. Namen und Adressen kommen nicht in Logs.
- Mit dem Haken „aus“ bei `address_from_scope` geht der Einladungslink nicht ungeprüft an eine Adresse, die eine Abteilungsleitung gesetzt hat. Damit ist das Restrisiko aus 4-iii abgemildert.
- Im Bereich ruft die Oberfläche keine vereinsweiten Endpunkte auf (Gruppen, Konten, Auskunft, `next-number`). Das prüft ein Test mit der Anfrage-Liste wie in `members-scoped.test.tsx`.

## Bedienung
- Es gibt keinen Assistenten. „Neues Mitglied“ hat einen Schritt, bei 360 px eine Spalte, Material-3-Tokens aus `web/ui`.
- Im Bereich steht die Abteilung als erstes Feld nach dem Namen, mit der Beschriftung „Abteilung (Pflicht)“.
- Meldungen erscheinen in Alltagssprache, ohne Fehlercodes.

## Vorbild
hitobito: Personen entstehen in der eigenen Gruppe. Wer nicht bearbeiten darf, sieht die Person nur lesend und ohne Begründung. Diese Darstellung übernehmen wir.

## Später
- `next-number` im Bereich, mit einem Vorschlag ohne vereinsweiten Lesezugriff.
- Austritt im Bereich, falls Vereine das brauchen.
- Lockerung für beendete Zugehörigkeiten außerhalb nach einer Frist.
- Hinweis zu Adressen aus dem Bereich auch auf der Kontenseite und bei Rundmails.
