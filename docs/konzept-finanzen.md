# Konzept: Paket Finanzen mit Modul `finanzen` (Vereinskasse)

Stand: freigegeben 2026-11-24. Überarbeitet nach dem unabhängigen Gegenlesen vom 2026-11-24 (Abschnitt 15); alle Entscheidungen E1–E17 freigegeben vom Maintainer am 2026-11-24 (Abschnitt 11). Grundlage: Entscheidungen des Maintainers vom 2026-11-24 (Paket statt Großmodul; der Verein führt heute ein einfaches Kassenbuch; er hat einen wirtschaftlichen Geschäftsbetrieb, die Zuordnung zu den vier Bereichen ist Pflicht; Pull über den Kern; B8 bleibt in `beitraege`; Kalenderjahr; Kleinunternehmer; Altbestand aus Excel/CSV), [Architektur](architektur.md), [Konzept Beiträge](konzept-beitraege.md), [Konzept Spenden und Ehrenamt](konzept-spenden.md), [Modul-Menü](../sdk/nav.md), [Obere Leiste](../sdk/topbar.md), [Pflicht-Endpunkte](../sdk/pflicht-endpunkte.md) (Aufruf-Token, `vos-setup.v1`, `vos-club-export.v1` mit Cursor), [Kern erreichen](../sdk/kern-erreichen.md), [Benachrichtigungen](../sdk/notifications.md), [Supervisor-Schnittstelle](supervisor-schnittstelle.md) (Katalog, signierter Katalog, Aufträge, Zustimmung).

**Alle steuerlichen und rechtlichen Aussagen sind fachliche Annahmen, nicht geprüft.** Sie stammen aus Websuchen am 2026-11-24 (Quellen in Abschnitt 14, Eckwerte im Review bestätigt) und werden zu Mensch-Prüfpunkten R1…R16 (Abschnitt 8). VereinOS leistet keine Steuerberatung: Das Modul rechnet, ordnet zu, warnt und druckt; die Verantwortung für Steuererklärung, Gemeinnützigkeit und Umsatzsteuer bleibt beim Verein.

## 1. Ziel

Der Kassenwart führt das **Kassenbuch** des Vereins in VereinOS statt in Excel: Einnahmen und Ausgaben je Konto (Girokonto, Theke, Festkasse), jede Buchung mit Belegnummer und **Pflichtzuordnung zu einem der vier Bereiche** (ideeller Bereich, Vermögensverwaltung, Zweckbetrieb, wirtschaftlicher Geschäftsbetrieb). Zum Jahresende druckt er die **Jahresübersicht** (Einnahmen-Überschuss-Rechnung je Bereich) und den **Kassenbericht** für die Mitgliederversammlung; die gewählten **Kassenprüfer** prüfen mit Leserechten und geben einen **Prüfvermerk**; das Jahr wird **abgeschlossen** und ist danach unveränderlich.

Für den Kassenwart ist das ein Bereich **„Finanzen“**: Kasse, Beiträge, Spenden und später Ehrenamt erscheinen unter einem Menüpunkt, werden als **Paket** installiert und gemeinsam geprüft. Technisch bleiben es getrennte Module mit eigener Datenbank, eigenem Datenschlüssel und eigenen Rechten. Beiträge, Spenden und Ehrenamt bleiben Nebenbücher und liefern **Buchungsvorschläge ohne direkte Identifikatoren** an die Kasse (Abschnitt 3.3).

**Drei Etappen** (Abschnitt 10):

1. **„Jahresbericht 2026“** – eigenes frühes Release Ende Januar 2027: Kassenbuch mit Bereichen, Import des Altbestands aus Excel/CSV, Jahresübersicht mit Ampeln, Kassenbericht als Druck, Oberfläche. Die Kassenprüfung 2026 läuft auf Papier mit dem Druck und dem Excel-Original. 2027 kann bis zum Release in Excel weiterlaufen und wird mit demselben Import ins offene Jahr 2027 übernommen.
2. **„Abschluss und Prüfung“** – vor dem Abschluss 2027: Theke als offene Ladenkasse mit Tageslosung, Kassenzählung, Teilkassen, Jahresabschluss, Prüfvermerk, Vier-Augen, Haushaltsplan.
3. **„Paket“** – Kern-Jobs (Buchungsvertrag, Menügruppe, Paket-Installation), Eingangskorb, Lieferungen der Nebenbücher, Kontoabgleich, B8.

**Nicht im Umfang:** doppelte Buchführung (SKR 42/49, Bilanz), DATEV-Export, Umsatzsteuer (der Verein ist Kleinunternehmer; keine USt-Felder, nur Überwachung der Grenzen), Steuererklärung, Lohn, Rechnungen, **Einzelverkaufserfassung an der Theke** (kein Kassensystem, E13), Bankverbindung (FinTS/EBICS; Kontoauszüge lädt ein Mensch als Datei hoch), Belege als Datei (Belegnummer, Papier beim Verein; „Später“), Mittelverwendungsrechnung.

## 2. Begriffe

| Begriff | Bedeutung |
|---|---|
| **Paket „Finanzen“** | Zusammenstellung von Modulen (`finanzen` Pflicht; `beitraege`, `spenden`, `ehrenamt` wählbar), die der Kern gemeinsam anbietet, installiert und in einer **Menügruppe** zeigt. Kein eigener Container. |
| **Menügruppe** | vom Kern festgelegte Kennung (zuerst nur `finanzen`), unter der Module Seiten anmelden; im Raster eine Kachel, im Modul-Menü eine gemeinsame Navigation. |
| **Konto** (`accounts`) | `BANK` (Girokonto) oder `CASH` (Barkasse). Eine Barkasse hat einen **Modus**: `LEDGER` (jede Ein- und Auszahlung einzeln, z. B. Vereinskasse des Kassenwarts) oder `OPEN_TILL` (offene Ladenkasse: Ausgaben einzeln, Einnahmen als **Tageslosung** aus der Zählung, z. B. Theke). Mit Vorgabe-Bereich und -Kategorie. |
| **Buchung** (`entries`) | Geldbewegung auf einem Konto: Einnahme, Ausgabe oder Umbuchung zwischen eigenen Konten. Unveränderlich; Korrektur nur über **Storno** und neue Buchung. Aufteilbar in **Positionen**. |
| **Position** (`entry_lines`) | Teilbetrag mit **Bereich** (Pflicht), Kategorie (Pflicht), Kostenstelle (frei). |
| **Bereich** | `IDEELL`, `VV` (Vermögensverwaltung), `ZB` (Zweckbetrieb), `WGB` (steuerpflichtiger wirtschaftlicher Geschäftsbetrieb). Umbuchungen haben keinen Bereich. |
| **Kategorie** | Einnahme- oder Ausgabeart mit Vorgabe-Bereich, z. B. „Mitgliedsbeiträge“ (IDEELL), „Zinsen“ (VV), „Startgelder Turnier“ (ZB), „Thekenumsatz Vereinsheim“ (WGB), „Bandenwerbung“ (WGB). Vorlage „Sport“ mit ≤ 20 Kategorien; frei erweiterbar. |
| **Kostenstelle** | optional: Abteilung (Kennung aus dem Kern) oder Vorhaben („Sommerfest 2027“). |
| **Beleg** | Belegnummer, fortlaufend und lückenlos je Konto und Jahr (`K1-2027-0042`); der Papierbeleg trägt dieselbe Nummer. |
| **Tageslosung** | Einnahme einer offenen Ladenkasse, rückgerechnet: Endbestand (Zählung) − Anfangsbestand + Ausgaben und Entnahmen − Einlagen. |
| **Buchungsvorschlag** | von einem Nebenbuch über den Kern geliefert (`vos-ledger.v1`) oder aus einer Kontoauszugszeile erzeugt; wird erst durch einen Menschen zur Buchung. |
| **Bankzeilen-Schlüssel** (`line_key`) | eindeutige Kennung einer Kontoauszugszeile: `acct_svcr_ref` der Bank, sonst ein Hash über Konto, Buchungstag, Betrag und normalisierten Verwendungszweck – berechnet von `sdk/voscamt` in Kasse und `beitraege` gleich (Abschnitt 3.4). |
| **Geschäftsjahr** | Kalenderjahr (Maintainer). Zustände `OPEN` → `CLOSED`; Prüfvermerk nur auf `CLOSED`. |
| **Kassenprüfer** | von der Mitgliederversammlung gewählt; liest alles im Paket, bucht nie, gibt den Prüfvermerk. |
| **Freigabe** (`approvals`) | schwebender Auftrag (Storno, Differenz, Abschluss, Wiederöffnen …), der erst mit der Bestätigung einer zweiten Person wirkt. |

## 3. Abgrenzung

### 3.1 Kern ↔ Module

| Daten | Wo | Warum |
|---|---|---|
| Mitglieder, Abteilungen, Rollen | Kern; `finanzen` liest Abteilungen für Kostenstellen, das Kontoverzeichnis für Teilkassen, Rollen für die Benachrichtigungsrolle | wie `beitraege`/`spenden`; keine Namen im Modul |
| Menügruppe, Paket, Installation mehrerer Module | Kern (neu: K-F1, K-F2a–c) | nur der Kern kennt alle Module und installiert |
| Vertrag `vos-ledger.v1`, Weiterleitung | Kern (neu: K-F3), speichert dabei nichts | Module sprechen nie direkt miteinander |
| Konten, Buchungen, Kategorien, Zählungen, Haushalt, Abschluss, Prüfvermerk | Modul `finanzen` | eigener Zweck, eigene Fristen |
| Sollposten, Mandate, Zuwendungen, Abrechnungen, Beitrags-Abgleich (B8) | bleiben in `beitraege`, `spenden`, `ehrenamt` | Nebenbücher |
| Datenschlüssel, Restore-Markierung | Kern leitet ab, Supervisor legt ab (`data_key: true`) | wie `beitraege` (V3a): `restored_at` für die Restore-Sperre; verschlüsselt werden Kontoauszugsfelder |
| Benachrichtigungen | Kern, `core.notifications.send` an die Rolle aus den Einstellungen | Hinweis, kein Sicherheitsmerkmal |

**Berechtigungen von `finanzen`** (Zustimmungsdialog, F1a): `core.departments.read`, `core.members.read`, `core.roles.read`, `core.notifications.send`; ab F8 zusätzlich `core.ledger.read`. F9 meldet nur die Menügruppe an: Ein Recht ohne Code, der es nutzt, widerspräche der Datensparsamkeit, und der Zustimmungsdialog beschriebe eine Funktion, die es noch nicht gibt. Kommen F9 und F8 in dasselbe Release, stimmt die Administration einmal zu.

### 3.2 Paket und Menügruppe: was der Kern braucht

Heute zeigt die [Leiste](../sdk/topbar.md) jedes Modul als eigene Kachel; jedes Modul bekommt dort zwar die Liste der Module, die das Konto sehen darf, aber das [Modul-Menü](../sdk/nav.md) nimmt **nur Links derselben Origin** an, und jedes Modul hat eine eigene Subdomain. Installiert wird je Modul mit eigenem Zustimmungsdialog; der Supervisor nimmt einen Auftrag zur Zeit an.

**Abwärtsverträglichkeit (E16).** Additiv sind nur **Antworten** (`/api/v1/topbar`, `GET /v1/catalog`): ältere Leisten ignorieren neue Felder. **Manifest und signierter Katalog sind strikt:** Der Kern liest Manifeste mit `DisallowUnknownFields`, das Schema hat `provides.additionalProperties: false`, und ein unbekanntes Feld macht den ganzen signierten Katalog ungültig. Deshalb:

- Pakete stehen in einer **eigenen Datei**: `/usr/share/vereinos/packages.json` aus dem `.deb` (nicht im Ordner `catalog/`, dort erwartet der Supervisor nur Modul-Ordner); im signierten Weg als eigene Datei `vereinos-packages.json` mit eigener Signatur und Namensraum `vereinos-packages`. Ein älterer Supervisor kennt die Datei nicht und ignoriert sie.
- `provides.group` und `provides.ledger` kommen **erst nach K-F1 bzw. K-F3** ins Schema und erst danach ins Manifest von `finanzen` und den Nebenbüchern (Jobs F9, B9, S7, EA7). Solche Manifeste gehen nur mit dem `.deb` aus, das den passenden Kern enthält (Mindest-Kernversion im Release-Hinweis), und in einen signierten Katalog erst als neues Katalogformat (`format: 2`, eigener Dateiname), das ältere Supervisoren nicht lesen. Bis dahin funktioniert `finanzen` als einzelnes Modul.

**K-F1 Menügruppe:**
- Manifest (nach K-F1): `provides.group: {"id": "finanzen", "pages": [{"path": "/", "label": {"de": "Kassenbuch", "en": "Cash book"}, "icon": "list", "order": 10}, …]}` – höchstens 6 Seiten, `path` relativ zum Modul-Host, `icon` aus der Liste von `nav.v1`. Gruppen-IDs legt **der Kern** fest (zuerst nur `finanzen`, Name „Finanzen“/„Finances“); eine unbekannte Gruppe ignoriert er mit Warnung.
- `GET /api/v1/topbar` liefert additiv `groups: [{"id", "name", "url", "pages": [{"module", "label", "icon", "url"}]}]`. **Gefiltert wird nach Sichtbarkeit des Moduls** (wie heute `modules`), nicht nach einzelnen Rechten – so erfährt kein Modul mehr über die Rechte des Kontos als heute. Ob eine Seite tatsächlich erlaubt ist, prüft das Modul selbst. `url` der Gruppe ist die erste Seite des ersten sichtbaren Moduls (ein Kassenprüfer nur mit `beitraege.lesen` landet so in `beitraege`).
- Das Raster zeigt die Gruppe als **eine Kachel „Finanzen“**; ihre Module fehlen dann einzeln. Ohne installiertes `finanzen` zeigt der Kern die Module wie bisher.
- `nav.v1` mit Attribut `group="finanzen"` **ruft nichts selbst ab**: Die Leiste löst nach dem Laden das Ereignis `vos-topbar-groups` aus (`detail: groups`); das Menü übernimmt daraus die Seiten der Gruppe vor den eigenen Kindern. Links auf andere Modul-Hosts sind dabei erlaubt, weil ihre Adressen vom Kern kommen (nur `https` auf ausgelieferten Modul-Hosts). `sdk/nav.md` beschreibt den neuen Fall; das Menü bleibt keine Sicherheitsgrenze.

**K-F2 Paket im Katalog und Installation mit einer Zustimmung** (drei Jobs):
- *K-F2a:* `packages.json` (`{"format": 1, "packages": [{"id": "finanzen", "name", "description", "modules": ["finanzen"], "optional": ["beitraege", "spenden", "ehrenamt"]}]}`), signierter Weg, Supervisor liefert Pakete additiv in `GET /v1/catalog`; Pakete mit Modulen außerhalb des Katalogs oder aus `packaging/unreleased-modules` fallen weg.
- *K-F2b:* Ein Dialog unter *Verwaltung → Module* zeigt je gewähltem Modul dieselben Angaben wie heute (Rechte, Egress, Datenbank, Gast-Rechte, `manifest_sha256`) und die **zusammengeführten Rollenvorschläge**. Eine frische Bestätigung deckt alle; der Kern speichert je Modul eine eigene Zustimmung (Prüfprotokoll mit Paket-Kennung) und stellt die Aufträge nacheinander. Scheitert ein Modul, bleiben die installierten; „Rest erneut versuchen“. Kein Rückbau.
- *K-F2c:* Der Schreibtisch fasst die Einrichtungs-Karten der Gruppe zu **„Finanzen einrichten“** zusammen (Reihenfolge `finanzen`, Beiträge, Spenden, Ehrenamt; Stand je Modul aus `modsetup`, `vos-setup.v1` unverändert). Die Benachrichtigungs-Einstellungen zeigen die Arten der Gruppe unter „Finanzen“.
- **Rollenvorschläge:** `role_hints` dürfen nur eigene Rechte enthalten. „Zusammenführen“ heißt deshalb: **Jedes Modul** des Pakets schlägt selbst `kassenwart`, `kassenpruefer` (nur Leserechte) und `vorstand` vor; der Dialog zeigt je Rolle die Summe. Die Ergänzung in `beitraege`/`spenden`/`ehrenamt` ändert `provides` und braucht beim Update eine Zustimmung – sie kommt deshalb im selben Job wie `provides.ledger` (B9, S7, EA7), damit es bei einer Zustimmung bleibt.

### 3.3 Buchungsvorschläge der Nebenbücher: `vos-ledger.v1` (Pull über den Kern)

Entschieden (E1): **Die Kasse holt ab, der Kern leitet weiter und speichert nichts.** Vorbild ist `vos-club-export.v1` mit Cursor; der Kern hat mit `modcall` (Aufruf-Token je Anfrage, `vos_path` bindet die Query) und dem Circuit-Breaker alles dafür. Push hätte eine dauerhafte Warteschlange im Kern gebraucht.

- **Quelle:** Manifest (nach K-F3) `provides.ledger: {"kinds": [{"kind": "fees.collection", "name": {…}, "personal": false}, …]}`. `personal: true` kennzeichnet Arten mit Einzelposten (siehe unten); der Zustimmungsdialog zeigt das wie bei `provides.tools`. Endpunkte mit Aufruf-Token: `GET /vos/ledger?after=<seq>&limit=≤200` und `GET /vos/ledger/ids?year=YYYY` (alle Eintrags-IDs und Revisionen des Jahres, für die Abstimmung).
- **Feed in der Quelle:** Tabelle mit `seq INTEGER PRIMARY KEY AUTOINCREMENT` (keine Wiederverwendung), geschrieben in derselben Transaktion wie das fachliche Ereignis; Einträge werden nie geändert, Korrekturen sind neue Revisionen oder `reverses`; IDs sind UUIDs. Jede Antwort trägt `epoch` (zufällig bei Anlage des Feeds, **neu nach bestätigtem Restore der Quelle**) und `head` (höchste `seq`).
- **Kasse:** Berechtigung `core.ledger.read`; Rückweg `GET http://core:8080/api/v1/module/ledger` (Quellen mit Name, Arten, Erreichbarkeit) und `…/ledger/{modul}?after=&limit=` bzw. `…/ids?year=`. Der Kern prüft Rechte beider Seiten, ruft mit 8 s Zeitlimit, höchstens 256 KiB, prüft die Antwort gegen `vos-ledger.v1.json` (unbekannte Felder, Steuerzeichen, Texte über 140 Zeichen → `502 invalid_source_response`) und zählt Abrufe je Paar im Prüfprotokoll ohne Inhalt.
- **Schonender Abruf:** Der Rückweg ist begrenzt (20 Anfragen/s, 16 Verbindungen). Die Kasse holt Quellen **nacheinander**, je Quelle eine Anfrage zur Zeit, mit kurzer Pause zwischen Seiten. Bei `502` bleibt der Cursor stehen; nach drei Fehlschlägen in Folge geht „Quelle liefert ungültige Daten“ an die Benachrichtigungsrolle, danach nur noch täglich ein Versuch.
- **Restore der Quelle:** Ändert sich `epoch` oder liegt der Cursor über `head`, setzt die Kasse den Cursor auf 0 und liest neu. Einträge mit bekannter `(id, rev)` vergleicht sie über einen Hash des Inhalts; Abweichungen erscheinen als **Konflikt** (nie still verworfen). Einträge, die in der Kasse gebucht sind, in der Quelle aber fehlen, zeigt die Abstimmung (5.12).
- **Eintrag:** `id`, `rev`, `kind`, `date`, `direction` (`IN`/`OUT`), `amount_cents` (> 0), `account_hint` (`BANK`/`CASH`), `area_hint`, `category_hint` (Schlüssel der Kategorie-Vorlage), `text` (≤ 140, aus festen Vorlagen), `count`, `bank_ref` (`msg_id`, `pmt_inf_id`, `end_to_end_id`, `line_key`), `reverses`, `doc_ref`.
- **Personenbezug ehrlich (E3):** Der Vertrag enthält **keine direkten Identifikatoren** (keine Namen, Pseudonyme, IBAN, Mitgliedsnummern, Mandatsreferenzen, keine freien Texte der Quelle). Einzelposten (eine Rücklastschrift, eine Ehrenamts-Auszahlung `EA-…`, eine Überweisung aus B8 mit `line_key`, eine Tagessumme mit nur einer Spende) sind aber **pseudonyme personenbezogene Daten**: Das Nebenbuch und der Kontoauszug erlauben die Zuordnung. Sie tragen `personal: true`, stehen im Verzeichnis beider Module (Abschnitt 7), und wo es fachlich geht, wird zusammengefasst (Rücklastschriften je Tag und Lauf, wenn die Bank sie gesammelt belastet).

**Was die Quellen liefern:**

| Quelle | Eintrag | Bereich (Vorschlag) |
|---|---|---|
| `beitraege` | Einzugslauf `BOOKED`: eine Einnahme je Lauf (`msg_id`/`pmt_inf_id`); Rücklastschriften: je Lauf und Tag zusammengefasst, sonst je Einzugsposten (`end_to_end_id`, `personal`); Bankgebühr; Überweisungen aus B8: je Bankzeile mit `line_key` (`personal`); übrige Überweisungen und Barzahlungen: Summe je Tag und Zahlart; Erstattung | IDEELL, Mitgliedsbeiträge |
| `spenden` | Geldspenden: Summe je Tag, Zahlart und „zweckgebunden ja/nein“ (`personal`); Storno als `reverses`. Sach- und Aufwandsspenden nicht (kein Geldfluss, R9) | IDEELL, Spenden |
| `ehrenamt` | Auszahlung `PAID`: eine Ausgabe je Abrechnung `EA-…` (`personal`), bar als `CASH` | ideell oder Zweckbetrieb nach Anspruchsgrundlage; Mensch bestätigt |
| `imkerei` (später) | Verkauf: Summe je Tag | WGB oder ZB (Hinweis) |

**Doppelzählung vermeiden (A2).** Beim Anschließen einer Quelle im Eingangskorb ist ein **Stichtag** Pflicht („Einträge vor dem TT.MM.JJJJ sind schon von Hand gebucht“, Vorgabe: Beginn des offenen Jahres). Ältere Einträge landen automatisch als `IGNORED` mit Grund `before_cutoff` und erscheinen so in der Abstimmung. Vorschläge mit Datum in einem `CLOSED`-Jahr kommen nie in eine Sammelübernahme. Jeder Vorschlag wird vor dem Buchen gegen vorhandene Buchungen geprüft (gleicher `line_key` → nur „verknüpfen“; gleiche Summe ±3 Tage → Warnung „mögliche Doppelbuchung“).

### 3.4 Kontoabgleich in der Kasse und B8 in `beitraege`

Entschieden (E2): **B8 bleibt in `beitraege` mit eigenem Upload**; die Kasse hat ihren eigenen Abgleich. Derselbe Kontoauszug kann also in beide Module geladen werden. Damit eine Bankzeile nur einmal als Geld zählt:

- **Gemeinsamer Parser** `sdk/voscamt` (Job X2) für beide Module, mit derselben Funktion `LineKey` (`acct_svcr_ref`, sonst Hash über Konto, Buchungstag, Betrag und normalisierten Verwendungszweck). Gleiche Datei → gleiche Schlüssel in beiden Modulen.
- **B8 bucht nie in die Kasse.** Bestätigt der Kassenwart in `beitraege` eine Zuordnung Bankzeile → Sollposten, entsteht dort eine Zahlung `TRANSFER` mit `line_key`, und der Feed liefert einen Eintrag mit genau diesem `line_key` (B9).
- **In der Kasse gilt: eine Bankzeile, höchstens eine Buchung** (`UNIQUE(account_id, line_key)` an den Bankzeilen und den Buchungen aus Bankzeilen). Kommt der B8-Eintrag zuerst, wird er beim Import der Bankzeile automatisch als Vorschlag **verknüpft** (eine Buchung, Kategorie Mitgliedsbeiträge). Ist die Bankzeile schon gebucht, wird der Eintrag nur verknüpft (`MATCHED`), nie neu gebucht (`409 bank_line_booked`). Hat der Kassenwart die Zeile in der Kasse einer anderen Kategorie zugeordnet, zeigt die Kasse einen Konflikt „Beiträge ordnet diese Zeile als Mitgliedsbeitrag zu“.
- Bankzeilen, die B8 nicht zuordnet (Rechnungen, Spenden ohne `spenden`-Erfassung), bucht nur die Kasse. Namen und IBAN der Einzahler liegen damit in zwei Modulen – je mit eigenem Zweck, verschlüsselt und kurz befristet (Abschnitt 7).

### 3.5 Fachliche Abgrenzung

- **Einnahmen-Überschuss-Rechnung, keine Bilanz.** Zufluss und Abfluss zählen im Jahr der Zahlung. Abschreibungen und Forderungen gibt es nicht (R12).
- **Kleinunternehmer:** Beträge ohne USt-Felder. Die Ampel überwacht die Grenzen des § 19 UStG über Kategorien mit `taxable_turnover`. Wird der Verein umsatzsteuerpflichtig, ist das ein eigener späterer Job (USt je Position, Voranmeldung über Steuerberatung).
- **Theke (E13):** offene Ladenkasse mit Tageslosung aus der Zählung, **keine Einzelverkäufe**. Damit ist das Modul kein elektronisches Aufzeichnungssystem mit Kassenfunktion (§ 146a AO, KassenSichV: TSE, Belegausgabe, Mitteilung) – Annahme, R3. Oberfläche und Verfahrensdokumentation sagen: „Kein Kassensystem. Keine Einzelverkäufe erfassen.“
- **Rücklagen** (§ 62 AO) nur als Liste mit Beschluss (F6, niedrige Priorität: unter 100.000 € Jahreseinnahmen entfällt die zeitnahe Mittelverwendung).
- **Später möglich ohne Umbau:** jede Kategorie hat ein freies Feld „Konto im Kontenrahmen“ für SKR 42/49 und DATEV.

## 4. Datenmodell `finanzen` (SQLite)

Wie `beitraege`: `STRICT`, UUIDv4 als `TEXT`, Datum ISO, Beträge **Cent als INTEGER** (Summen `int64` mit Überlaufprüfung), nur EUR; Kern-Kennungen ohne Fremdschlüssel.

```
settings        id=1, notify_role? (Vorgabe `vorstand`), four_eyes (bool, Vorgabe false), small_business (bool, Vorgabe true),
                template (SPORT|CULTURE|SUPPORT|EMPTY), key_check, restore_ack, created_at
fiscal_years    year PK, state (OPEN|CLOSED), closed_at?, closed_by_sub?, chain_head?, reopen_count
accounts        id, code UNIQUE (K1, B1 …; Präfix der Belegnummer), name (1–60), kind (BANK|CASH), cash_mode (LEDGER|OPEN_TILL)?,
                default_area?, default_category_id?, iban_last4?, department_id?, active, created_by_sub
opening_balances account_id, year, amount_cents, source (MANUAL|CARRIED|IMPORT), PK(account_id, year)
categories      id, key UNIQUE, name JSON (de, en), direction (IN|OUT|BOTH), default_area, taxable_turnover (bool),
                sport_event (bool, § 67a AO), chart_account?, active
cost_centers    id, name (1–60), department_id?, active
entries         id, account_id, year, number, doc_no (= `<code>-<year>-<number>`), booked_on, kind (IN|OUT|TRANSFER_OUT|
                TRANSFER_IN|TAKINGS), amount_cents (> 0), text (≤ 140), transfer_pair_id?, reverses_id?,
                source (MANUAL|LEDGER|BANK|IMPORT|COUNT), ledger_ref?, line_key?, created_by_sub, created_at, late (bool),
                prev_hash, hash, retain_until; UNIQUE(account_id, year, number); UNIQUE(reverses_id) WHERE reverses_id IS NOT NULL;
                UNIQUE(account_id, line_key) WHERE line_key IS NOT NULL
entry_lines     entry_id, line_no, area (IDEELL|VV|ZB|WGB), category_id, cost_center_id?, amount_cents, PK(entry_id, line_no)
drafts          id, account_id, payload JSON, created_by_sub, created_at   (Fristen siehe unten)
cash_counts     id, account_id, counted_on, denominations JSON, counted_cents, book_cents, diff_cents, takings_entry_id?,
                diff_entry_id?, counted_by_sub, witness_sub?, note? (≤ 200), hash, retain_until
approvals       id, action (REVERSE|CASH_DIFF|CLOSE_YEAR|REOPEN_YEAR|ACCOUNT_CHANGE|…), payload JSON, payload_sha256,
                requested_by_sub, requested_at, decided_by_sub?, decided_at?, state (PENDING|APPROVED|REJECTED|EXPIRED), expires_at
ledger_sources  source PK, cutoff_on, cursor, epoch, last_ok_at, failures
ledger_inbox    source, id, rev, payload JSON, payload_sha256, state (NEW|BOOKED|MATCHED|IGNORED|SUPERSEDED|CONFLICT),
                entry_id?, decided_by_sub?, decided_at?, ignore_reason?, retain_until, PK(source, id, rev)
bank_imports    id, account_id, file_sha256, statement_from, statement_to, format (CAMT053|CSV), line_count, imported_by_sub, imported_at;
                UNIQUE(account_id, file_sha256)
bank_lines      id, import_id, account_id, line_key, booked_on, amount_cents (±), end_to_end_id?, bank_ref?,
                counterparty_enc?, purpose_enc?, state (OPEN|BOOKED|IGNORED), entry_id?, cleared_at?; UNIQUE(account_id, line_key)
match_rules     id, pattern (≤ 60), direction, category_id, area, created_by_sub   (deterministisch, keine KI)
budgets         id, year, version, state (DRAFT|ADOPTED), adopted_on?, adopted_by (≤ 200), created_by_sub
budget_lines    budget_id, category_id?, area?, cost_center_id?, amount_cents
reserves        id, year, kind (FREE|PURPOSE|REPLACEMENT|OTHER), purpose (≤ 200), resolution_ref (≤ 200), amount_cents, released_year?
audit_drafts    id, year, created_by_sub, snapshot JSON, snapshot_sha256, result, findings?, recommend_discharge, state (OPEN|SIGNED)
audit_signatures audit_draft_id, sub, display_name (Kopie), signed_at, PK(audit_draft_id, sub)
audits          id, year, audit_draft_id, audited_on, auditors JSON, result (CLEAN|FINDINGS), findings?, recommend_discharge,
                snapshot_sha256, created_at   (entsteht mit der letzten Unterschrift, unveränderlich)
scopes          sub, account_id, PK(sub, account_id)
audit_log       id, at, sub, action (ENTRY_BOOKED|ENTRY_REVERSED|COUNT_SAVED|YEAR_CLOSED|YEAR_REOPENED|AUDIT_SIGNED|ACCOUNT_CHANGED|
                SCOPE_CHANGED|IMPORT_DONE|APPROVAL_…|RESTORE_ACK|…), object_id, detail (ohne Texte, Beträge, Namen)
```

- **Unveränderlich:** `entries`, `entry_lines`, `cash_counts`, `audits`, `audit_signatures` per Trigger; `DELETE` nur im Fristlauf nach `retain_until`.
- **Belegnummer** in derselben Transaktion (`_txlock=immediate`): `MAX(number)+1` je Konto und Jahr, lückenlos; Storno bekommt eine eigene Nummer. Nach Restore „nächste Nummer ab …“ (Abschnitt 9).
- **Hash-Kette je Jahr** über alle Buchungen (`prev_hash`, `hash` = SHA-256 der kanonischen Zeile samt Positionen). Ein Anker außerhalb der Datei: Der Kettenkopf geht **monatlich** als Benachrichtigung „Monatsanker“ an die Benachrichtigungsrolle und steht auf jedem Druck der Jahresübersicht und im Prüfvermerk.
- **Barkasse nie negativ:** Eine Buchung, nach der eine `CASH`-Kasse an irgendeinem Tag unter 0 stünde, wird abgelehnt (`409 cash_negative`), auch rückdatiert.
- **Gesperrtes Jahr:** keine Buchung mit `booked_on` in einem `CLOSED`-Jahr (`409 year_closed`); Korrektur als neue Buchung im offenen Jahr „Korrektur zu …“.
- **Zeitgerechtigkeit (R4):** Entwürfe für `CASH` verfallen am Ende des Tages, sonst nach 10 Tagen mit Hinweis ab Tag 3. Buchungen mit `created_at − booked_on` über 10 Tage (bar: über 1 Tag) bekommen `late = true` und erscheinen auf der Prüfseite als „Nachbuchung“; Ausnahme `source = IMPORT`. Nach Ablauf des Folgemonats warnt das Formular vor dem Buchen.
- **Fristen:** Buchungen, Positionen, Zählungen, Abschluss und Prüfvermerk: Ende des Jahres + 10 Jahre (E4, R2). `ledger_inbox`: wie die Buchung, `IGNORED` 1 Jahr nach Entscheidung. Kontoauszugsfelder (`counterparty_enc`, `purpose_enc`): geleert 90 Tage nach `BOOKED`/`IGNORED`, spätestens 12 Monate nach Import bzw. beim Jahresabschluss; Betrag, Tag und `line_key` bleiben. `approvals`: 1 Jahr. `drafts`: siehe oben.

## 5. Abläufe

1. **Einrichtung** (Assistent über `provides.setup`, „Später“/„Jetzt nicht“): Pflicht sind nur **erstes Geschäftsjahr** (Vorgabe: Vorjahr, wenn vor dem 1. April, sonst laufendes Jahr), **Konten mit Anfangsbestand** zum 1.1. (Hinweis: Bestand laut Kontoauszug bzw. Zählung vom 31.12.; je Konto Vorgabe-Bereich und -Kategorie, Theke als `OPEN_TILL` mit WGB) und **Vorlage** (Sport, Kultur, Förderverein, leer) mit Beispielen je Bereich. Benachrichtigungsrolle, Vier-Augen und „Kleinunternehmer“ (Vorgabe ja) liegen in den Einstellungen.
2. **Buchen** (Handy zuerst): Konto, Tag, Einnahme/Ausgabe, Betrag, Text, Kategorie. Der **Bereich** steht als vorbelegter Chip („Bereich: ideell ▾“) aus Kategorie, sonst Konto; er ist immer sichtbar und änderbar und serverseitig Pflicht. „Aufteilen“ in Positionen. „Buchen“ zeigt die Belegnummer groß zum Aufschreiben. Fester Hinweis: „Für Mitglieder genügt die Belegnummer; Einzelheiten stehen in Beiträge, Spenden, Ehrenamt.“
3. **Umbuchung** (Bareinzahlung, Wechselgeld): Paar `TRANSFER_OUT`/`TRANSFER_IN` mit je eigener Belegnummer, ohne Bereich, nicht in der Überschussrechnung.
4. **Storno:** mit Grund; Gegenbuchung mit eigener Nummer und `reverses_id`, danach „Neu buchen“ vorbelegt. Mit Vier-Augen als Freigabe (`approvals`), wirksam erst bei Bestätigung durch eine zweite Person.
5. **Theke als offene Ladenkasse** (F3a): Ausgaben aus der Thekenkasse werden einzeln gebucht (Beleg), Einlagen/Entnahmen als Umbuchung. **Tagesabschluss:** Zählprotokoll mit Stückelung → das Modul rechnet die **Tageslosung** (Endbestand − Anfangsbestand + Ausgaben und Entnahmen − Einlagen) und bucht sie als eine Einnahme `TAKINGS` mit Kategorie und Bereich des Kontos (z. B. „Thekenumsatz“, WGB); Druck „Kassenbericht Tag“ zum Ablegen. Eine negative Losung wird nicht gebucht, sondern als Fehler gezeigt („Ausgaben oder Entnahmen fehlen?“). Einzelverkäufe erfasst das Modul nicht.
6. **Barkasse mit Einzelaufzeichnung** (`LEDGER`, F3a): „Kasse zählen“ mit Stückelung; Soll aus dem Kassenbuch. Bei Differenz Pflicht-Begründung und **Differenzbuchung** (Kategorie „Kassendifferenz“), mit Vier-Augen als Freigabe. Optional Zeuge. Erinnerung an die Rolle nach 31 Tagen ohne Zählung und zum 31.12. **Festkasse:** öffnen (Umbuchung Wechselgeld), Tagesabschluss wie Theke, schließen (Rückumbuchung).
7. **Eingangskorb** (F8): je Quelle Stichtag beim Anschließen (Abschnitt 3.3); neue Einträge mit Vorschlag für Konto, Bereich, Kategorie; „Buchen“, „Mit Bankzeile verknüpfen“, „Ignorieren“ mit Grund. Neue Revision oder `reverses` → alter Eintrag `SUPERSEDED`, Vorschlag Storno und Neubuchung. Konflikte (gleiche `(id, rev)`, anderer Inhalt) sperren den Eintrag bis zur Entscheidung.
8. **Kontoabgleich** (F7): CAMT.053 oder Bank-CSV mit Profil je Bank → Vorschau (Zeitraum, Anzahl, Summe, schon bekannte Zeilen über `line_key` übersprungen, Salden gegen das Kassenbuch). Je Zeile ein Vorschlag: (a) Eingangskorb-Eintrag mit gleicher Referenz (`line_key`, `msg_id`, `end_to_end_id`), (b) vorhandene Buchung, (c) neue Buchung nach `match_rules`. Jeder Vorschlag braucht einen Klick; „alle eindeutigen übernehmen“ nur für (a) und (b) mit exakter Referenz und nie für gesperrte Jahre. Kein KI-Aufruf. Namen des Gegenübers sieht nur `finanzen.buchen`.
9. **Jahresübersicht** (jederzeit): Anfangs- und Endbestand je Konto; Einnahmen, Ausgaben, Überschuss **je Bereich**, Kategorie, Kostenstelle; Kettenkopf. **Ampeln** (Konstanten je Jahr im Code, unbekanntes Jahr grau „Grenze für 2028 nicht hinterlegt“): Einnahmen WGB brutto (Stornos mindern, Umbuchungen zählen nicht) gegen die Besteuerungsgrenze (gelb ab 80 %, rot darüber: „Steuerberatung hinzuziehen“); Einnahmen sportlicher Veranstaltungen (Kategorien `sport_event`) gegen die Zweckbetriebsgrenze § 67a AO, nur bei Vorlage „Sport“; Umsatz (`taxable_turnover`) gegen die Kleinunternehmer-Grenzen Vorjahr und laufendes Jahr; Gesamteinnahmen gegen die Grenze der zeitnahen Mittelverwendung. Fester Satz: „Diese Übersicht ersetzt keine Steuererklärung und keine Steuerberatung.“ Druck und CSV.
10. **Kassenbericht** für die Mitgliederversammlung: Bestände, Einnahmen und Ausgaben je Bereich und Kategorie, Vorjahresvergleich, ab F5 Haushalt Soll-Ist, ab F6 Rücklagen, ab F4b Hinweis auf den Prüfvermerk. Keine Personen, keine Einzelbuchungen. Vor dem Abschluss mit sichtbarem „Entwurf“ (Etappe 1 druckt immer so).
11. **Jahresabschluss** (F4a): Prüfliste (alle Barkassen zum 31.12. gezählt, Bankbestände gegen Kontoauszug bestätigt, keine Entwürfe und keine offenen Eingangskorb-Einträge des Jahres, Kette vollständig) und Vorschau „was danach nicht mehr geht“. „Jahr abschließen“ mit frischer Bestätigung (mit Vier-Augen als Freigabe) → `CLOSED`, Anfangsbestände des Folgejahres `CARRIED`. **Wiederöffnen** nur vor dem Prüfvermerk, mit Grund und immer mit einer **zweiten Person**: jedes andere Konto mit `finanzen.abschliessen` oder mit `finanzen.bestaetigen` (Vorstand), damit ein Verein mit einem Kassenwart nicht blockiert ist (E15). Im Prüfbericht sichtbar; nach dem Prüfvermerk nie.
12. **Kassenprüfung** (F4b): Prüfseite je Jahr: Kette, Belegnummern lückenlos, Stornos, Differenzen, Nachbuchungen, Wiederöffnungen, Änderungen an Konten und Teilkassen, Importe, Stichproben-Liste (zufällige Belegnummern). Ab F8 **Abstimmung je Quelle über Eintrags-IDs** (`/vos/ledger/ids`): gebucht, verknüpft, ignoriert (mit Grund, auch `before_cutoff`), in der Quelle nicht mehr vorhanden, fehlt in der Kasse. **Prüfvermerk:** ein Prüfer legt den Entwurf mit Snapshot an, jeder Prüfer (1–3) unterschreibt selbst mit frischer Bestätigung (`audit_signatures`); mit der letzten Unterschrift entsteht der unveränderliche Vermerk. Wer im Jahr gebucht, importiert oder Konten geändert hat, kann nicht Prüfer sein (`409 auditor_is_bookkeeper`); ein Zeuge einer Zählung darf es sein. Besitzt ein Prüfer `finanzen.buchen`, ohne es genutzt zu haben, nennt der Prüfbericht das. Druck „Prüfbericht“.
13. **Haushaltsplan** (F5): je Jahr Entwurf → „beschlossen am / durch“ (danach unveränderlich, neue Version für Änderungen); Soll-Ist in Übersicht und Kassenbericht.
14. **Import Altbestand** (F1c, Muster `spenden` S1c): Excel als CSV gespeichert (UTF-8 oder Windows-1252, Trenner `;` oder `,`), Spaltenzuordnung (Datum, Betrag bzw. Einnahme/Ausgabe getrennt, Text, Kategorie alt, Konto, Belegnummer alt) → Vorschau mit Fehlerliste je Zeile. Der **Bereich kommt aus der Zuordnung** „Kategorie alt → Kategorie neu (mit Bereich)“; dazu Sammelzuordnung markierter Zeilen und deterministische Textmuster. Import in **jedes offene Jahr** (2026, später 2027), als eine Transaktion, `source = IMPORT`, alte Belegnummer im Text; Pflicht: eingegebener Endbestand je Konto stimmt, sonst Abbruch. Hinweis im Import und in der Verfahrensdokumentation: Das Excel-Original bleibt für dieses Jahr die Grundaufzeichnung und wird mit den Papierbelegen 10 Jahre aufbewahrt (R16).

Alle Texte über i18n (de, en); Material-3-Tokens aus `web/ui`; Oberfläche unter `modules/finanzen/web`; Buchen und Zählen zuerst für das Handy.

## 6. Rechte und Rollen

| Recht | Darf | Rollenvorschlag |
|---|---|---|
| `finanzen.lesen` | Kassenbuch, Auswertungen, Haushalt, Kassenbericht (ohne Namen aus Kontoauszügen) | Vorstand |
| `finanzen.buchen` | auf allen Konten buchen, stornieren, zählen, Eingangskorb, Kontoabgleich, Import | Kassenwart |
| `finanzen.teilkasse` | nur auf zugeordneten Konten (`scopes`) buchen, zählen und deren Kassenbuch sehen; keine Jahresübersicht | Abteilungskassierer, Festkasse |
| `finanzen.bestaetigen` | nur Zweitbestätigung von Freigaben (Storno, Differenz, Abschluss, Wiederöffnen, Kontoänderung) | Vorstand |
| `finanzen.abschliessen` | Jahresabschluss, Haushalt beschließen, Rücklagen, Restore bestätigen | Kassenwart |
| `finanzen.pruefen` | alles lesen inkl. Prüfseite, Prüfvermerk anlegen und unterschreiben | Kassenprüfer |
| `finanzen.einrichten` | Konten, Kategorien, Kostenstellen, Teilkassen, Vier-Augen, Bankprofile, Quellen und Stichtage | Kassenwart |

- `right_requires`: alles außer `teilkasse` braucht `finanzen.lesen`. Teilkassen-Zuordnung im Modul, fail-closed (E5); ein Kern-Geltungsbereich für Modul-Rechte ist „Später“.
- Freigaben: die zweite Person ist nie die anfragende; sie bestätigt genau den gezeigten Inhalt (`payload_sha256`); Ablauf nach 7 Tagen.
- Rollenvorschläge von `finanzen`: `kassenwart` (alles außer `pruefen`, `bestaetigen`), `kassenpruefer` (`pruefen`), `vorstand` (`lesen`, `bestaetigen`). Keines in `provides.guest_rights`.
- Tabellentests je Route; dazu „Teilkasse fremdes Konto“ → `403`, „Teilkasse Jahresübersicht“ → `403`, „Prüfer hat gebucht/importiert“ → `409`, „Freigabe durch Anfragenden“ → `403 same_person`.

## 7. DSGVO

| Datenart | Zweck, Rechtsgrundlage | Frist |
|---|---|---|
| Buchungen (Betrag, Tag, Text, Kategorie, Bereich, Beleg-Nr.) | Aufzeichnungspflicht (§ 63 Abs. 3, § 147 AO); lit. c | Ende des Jahres + 10 Jahre (E4, R2) |
| Buchungstexte mit Namen | wie oben; lit. c | wie oben; Hinweis im Formular |
| Einzelposten aus Nebenbüchern (pseudonym, `personal`) | Aufzeichnung der Geldbewegung; lit. c | wie Buchungen; `/vos/erase` meldet sie als `retained` (Art. 17 Abs. 3 lit. b) |
| Kontoauszugsfelder (Name, IBAN-Ende, Verwendungszweck; verschlüsselt) | Abgleich; lit. c, f | 90 Tage nach Erledigung, spätestens 12 Monate nach Import geleert |
| Kassenzählung (wer, Zeuge) | Kassenführung; lit. c | wie Buchungen (R2 fragt, ob 8 Jahre genügen) |
| Prüfvermerk mit Namen der Prüfer | Nachweis gegenüber Mitgliederversammlung; lit. f (Vereinsdokumentation, nicht § 147 AO) | wie Buchungen |
| Teilkassen-Zuordnung, Freigaben | Rechteprüfung, Vier-Augen; lit. f | bis Aufhebung bzw. 1 Jahr |
| `audit_log` | Nachvollziehbarkeit, Teil der Verfahrensdokumentation; lit. f | 10 Jahre, ohne Texte, Beträge, Namen |

- Aus den Quellen kommen keine direkten Identifikatoren; Einzelposten sind trotzdem pseudonym personenbezogen und stehen so im Verzeichnis **beider** Module (Quelle: Empfänger „Vereinskasse im selben Verein“). Eine Verknüpfung „Person“ in der Kasse ist bewusst nicht vorgesehen.
- **`/vos/erase`:** löscht `scopes` und offene Freigaben der Person; Prüfer-Namen und Einzelposten bleiben (`retained`). Für die Auskunft bietet die Kasse eine **Suche im Buchungstext** mit `finanzen.buchen` (Muster „Auskunft über die Kassenwartin“, `beitraege` Ablauf 10).
- **`/vos/export`:** eigene Teilkassen, Freigaben, Unterschriften.
- **`/vos/records`** nach `vos-records.v2`; Empfänger Finanzamt (auf Anforderung) und Mitgliederversammlung (nur Kassenbericht ohne Personen); Maßnahmen: Hash-Kette mit Monatsanker, Abschlusssperre, Verschlüsselung der Kontoauszugsfelder. `docs/datenschutz/finanzen.md`.
- **Logs:** keine Texte, Beträge, Belegnummern, Namen; nur Anzahlen und Laufkennungen.

## 8. Rechtsrahmen (fachliche Annahmen, nicht geprüft) – Mensch-Prüfpunkte R1…R16

| # | Thema | Fachliche Annahme im Konzept | Mensch prüft | vor Job |
|---|---|---|---|---|
| R1 | Aufzeichnungspflicht | ordnungsmäßige Aufzeichnungen über Einnahmen und Ausgaben (§ 63 Abs. 3 AO); Buchführungspflicht nach § 141 AO erst über dessen Grenzen; EÜR genügt sonst | Pflichtumfang, getrennte Aufzeichnung je Bereich | F1a |
| R2 | Aufbewahrung § 147 AO | Bücher und Aufzeichnungen 10 Jahre, Buchungsbelege seit 2025 8 Jahre (BEG IV), ab Ende des Kalenderjahres; Kassenbuch = Aufzeichnung → 10 Jahre; Zählprotokolle evtl. Belege (8 Jahre) | Frist für Kassenbuch, Zählungen | F1b-i |
| R3 | Kassenführung | Einzelaufzeichnung (§ 146 Abs. 1 AO) mit Erleichterung für offene Ladenkasse: Tageslosung durch retrograden Kassenbericht mit Zählprotokoll; Kasse kassensturzfähig, nie negativ; ohne Einzelverkaufserfassung kein System nach § 146a AO/KassenSichV | Kassenbericht-Muster, Aufbewahrung der Zählprotokolle, Einordnung des Moduls | F3a |
| R4 | GoBD | Unveränderbarkeit, zeitgerechte Erfassung (bar täglich, unbar binnen 10 Tagen, spätestens bis Ende des Folgemonats), Ordnung, Vollständigkeit, Verfahrensdokumentation (Schreiben 2019, Änderungen 2024/2025) | Hash-Kette, Trigger, Sperre, Entwurfsfristen, Text `docs/finanzen-verfahren.md` | F1b-i |
| R5 | Sphärentrennung | vier Bereiche, aufteilbare Kosten; ab 2026 unterhalb der Besteuerungsgrenze keine Abgrenzung WGB/ZB nötig (§ 64 Abs. 3 S. 2 AO) – Modul verlangt den Bereich trotzdem (E8) | Kategorie-Vorlagen und Vorgabe-Bereiche (Sponsoring, Feste, Eintritt, Theke) | F1a-ii |
| R6 | Besteuerungsgrenze WGB | 2025 45.000 €, **ab 2026 50.000 €** Einnahmen einschließlich USt aus allen WGB (§ 64 Abs. 3 S. 1 AO) | Einnahmenbegriff, Zufluss | F1d |
| R7 | Zeitnahe Mittelverwendung | bis Ende des zweiten Folgejahres (§ 55 Abs. 1 Nr. 5 AO); entfällt bei Jahreseinnahmen bis 45.000 € (2025), **ab 2026 bis 100.000 €** | Einnahmenbegriff, Hinweistext | F1d |
| R8 | Rücklagen § 62 AO | zweckgebunden, Wiederbeschaffung, frei (≤ ⅓ Überschuss VV + 10 % der übrigen zeitnah zu verwendenden Mittel, nicht ausgeschöpfter Betrag in den zwei Folgejahren nachholbar); Bildung durch Beschluss | Arten, Grenzen, Nachholung | F6 |
| R9 | Unbare Vorgänge | Sach- und Aufwandsspenden sind keine Zahlungen; Darstellung im Kassenbericht/EÜR | Darstellung | S7, EA7 |
| R10 | Kleinunternehmer § 19 UStG | seit 2025: Gesamtumsatz Vorjahr ≤ 25.000 €, laufendes Jahr ≤ 100.000 € (Überschreiten wirkt sofort); Beiträge und Spenden sind keine Umsätze; als Kleinunternehmer brutto = netto | was zum Gesamtumsatz zählt, `taxable_turnover` der Vorlagen | F1d |
| R11 | Umsatzsteuer bei Pflicht | nicht im Modul; Hinweis auf Steuerberatung; Durchschnittssatz § 23a UStG ab 2026 bis 50.000 € | Hinweistext | F1d |
| R12 | Anschaffungen | keine Abschreibung in der EÜR des Moduls; GWG/AfA im WGB über Steuerberatung | Hinweistext | F1d |
| R13 | Kassenprüfung | Satzung regelt Zahl, Wahl, Umfang; Prüfer nicht im Vorstand, nicht buchend; Bericht an die MV | Felder und Text des Prüfberichts | F4b |
| R14 | Kontoauszüge, E-Rechnungen | Kontoauszug ist Buchungsbeleg und bleibt beim Verein; elektronisch empfangene Rechnungen (seit 2025) im Ursprungsformat außerhalb von VereinOS revisionssicher ablegen | Hinweistexte | F7a, F1b-i |
| R15 | Sportliche Veranstaltungen § 67a AO | Zweckbetrieb bis **50.000 €** Einnahmen einschließlich USt (ab 2026; vorher 45.000 €), Speisen, Getränke, Werbung ausgenommen | Kategorien `sport_event`, Ampel | F1d |
| R16 | Altbestand | für importierte Jahre bleibt das Excel-Kassenbuch die Grundaufzeichnung; Original und Papierbelege aufbewahren; Prüfung 2026 am Original | Hinweistext, ob der Import als Abschrift gekennzeichnet sein muss | F1c |

## 9. Sicherheit

- **Unveränderlichkeit und Kette:** Trigger, Storno statt Änderung, Hash-Kette je Jahr mit Monatsanker außerhalb der Datei (Benachrichtigung, Druck, Prüfvermerk). Gegen jemanden mit Schreibzugriff auf die Datei schützt das nicht vollständig (ehrlich in der Doku); Gegenmittel sind die Anker und Backups.
- **Abschlusssperre:** serverseitig (`409 year_closed`); Wiederöffnen nur vor dem Prüfvermerk mit zweiter Person (E15).
- **Restore-Sperre** (ab F1b-ii, wie `beitraege`/`spenden`): Ist `restored_at` neuer als `restore_ack`, sind Buchen, Storno, Zählen, Import, Abschluss und Prüfvermerk gesperrt (`409 restore_unconfirmed`), bis jemand mit `finanzen.abschliessen` mit frischer Bestätigung „Buchungen seit <Backup-Zeit> mit Kontoauszügen und Papierbelegen geprüft“ bestätigt und je Konto „nächste Belegnummer ab …“ setzt (nie kleiner als `MAX+1`). Lücken erscheinen im Prüfbericht als „Lücke nach Wiederherstellung“. Der Eingangskorb liest danach neu; Idempotenz über `(source, id, rev)` und Inhalts-Hash.
- **Vier-Augen (E6):** Vorgabe aus. Eingeschaltet laufen Storno, Differenz, Abschluss und Kontoänderung über `approvals`; die Wirkung entsteht erst bei der zweiten Bestätigung in derselben Transaktion. Wiederöffnen braucht immer zwei Personen. Ohne Vier-Augen: frische Bestätigung, `audit_log`, Prüfseite.
- **Teilkassen:** `scopes` fail-closed; Änderungen `SCOPE_CHANGED` mit Benachrichtigung.
- **Import:** höchstens 5 MiB, nur im Speicher, `encoding/xml` mit Tiefen- und Größengrenzen, keine externen Entitäten; Doppelimport über `file_sha256` und `line_key`; CSV-Export mit Formelschutz.
- **Datenschlüssel:** `data_key: true` für Kontoauszugsfelder, `key_check` und `409 key_changed` wie `beitraege`; Verlust von `core.key` trifft nur offene Bankzeilen.
- **vos-ledger.v1:** Der Kern leitet nur weiter; die Kasse vertraut den Hinweisen nicht (Mensch bestätigt). Eine kompromittierte Quelle kann Vorschläge fälschen, aber nicht buchen; Konflikte und die Abstimmung über IDs machen Manipulationen sichtbar.
- **Druckseiten:** `html/template`, CSP `default-src 'none'` mit Style-Hash, `no-store`, `nosniff`.

## 10. Aufteilung in Jobs (je ≤ 12 Akzeptanzkriterien)

Jeder Job trägt im Backlog „≤ 12 AK“. Die **Verfahrensdokumentation** `docs/finanzen-verfahren.md` entsteht als Grundfassung in F1b-i und wird von jedem Job ergänzt.

**Etappe 1 „Jahresbericht 2026“** – eigenes Release Ende Januar 2027:

| Job | Inhalt | Voraussetzung |
|---|---|---|
| **F1a** | Modul-Gerüst `modules/finanzen` (Manifest ohne `group`/`ledger`, Berechtigungen 3.1, Rechte, Rollenvorschläge, `data_key`, Pflicht-Endpunkte, `vos-records.v2`), `settings`, Geschäftsjahre, Konten mit Anfangsbestand und Vorgaben | R1 |
| **F1a-ii** | Kategorien mit Vorlagen (Sport ≤ 20, Kultur, Förderverein, leer), `taxable_turnover`, `sport_event`, Kostenstellen | F1a, R5 |
| **F1b-i** | Buchen: Einnahme/Ausgabe/Umbuchung, Positionen mit Pflicht-Bereich, Belegnummern, Trigger, Hash-Kette, Storno, `year_closed`; Grundfassung Verfahrensdokumentation | F1a-ii, R2, R4, R14 |
| **F1b-ii** | Entwürfe mit Fristen, `late`/Nachbuchung, `cash_negative` mit Rückdatierung, Restore-Sperre, Fristlauf, Monatsanker | F1b-i |
| **F1c** | Import aus CSV (Excel): Zuordnung Spalten und Kategorien inkl. Bereich, Sammelzuordnung, Textmuster, Fehlerliste, Endbestand-Prüfung, jedes offene Jahr | F1b-ii, R16; Beispieldatei des Excel-Kassenbuchs (erfundene Werte) liegt vor |
| **F1d** | Jahresübersicht je Bereich/Kategorie/Kostenstelle, Ampeln (WGB, § 67a, § 19 UStG, Mittelverwendung), Kassenbericht-Druck als Entwurf, CSV | F1b-i, R6, R7, R10–R12, R15 |
| **F2a** | Oberfläche `modules/finanzen/web`: Kassenbuch je Konto, Buchen am Handy mit Bereichs-Chip, Storno, Konten, Kategorien; Einrichtungs-Assistent; Browserprüfung | F1b-ii |
| **F2b** | Oberfläche Import, Jahresübersicht, Kassenbericht | F2a, F1c, F1d |

**Etappe 2 „Abschluss und Prüfung“** – vor dem Abschluss 2027:

| Job | Inhalt | Voraussetzung |
|---|---|---|
| **F3a** | Theke `OPEN_TILL` mit Tageslosung und Kassenbericht Tag, Kassenzählung `LEDGER` mit Differenz, Festkasse, Erinnerung (Backend) | F1b-ii, R3 |
| **F3b** | Teilkassen: `finanzen.teilkasse`, `scopes`, Sichtbarkeit, Tabellentests (Backend) | F1b-ii |
| **F3c** | Oberfläche Zählung, Tageslosung, Festkasse, Teilkassen | F2a, F3a, F3b |
| **F4a** | Jahresabschluss mit Prüfliste und Vorschau, Sperre, Übernahme der Bestände, Wiederöffnen mit zweiter Person (`finanzen.bestaetigen`) | F3a, R4 |
| **F4b** | Kassenprüfung: Prüfseite, Stichproben, Prüfvermerk mit `audit_drafts`/`audit_signatures`, `auditor_is_bookkeeper`, Prüfbericht-Druck | F4a, R13 |
| **F4c** | Oberfläche Abschluss und Kassenprüfung | F4a, F4b |
| **F4d** | Vier-Augen: `approvals` für Storno, Differenz, Abschluss, Kontoänderung; Ablauf, `same_person`; Oberfläche „Freigaben“ | F4a |
| **F5** | Haushaltsplan mit Versionen und Beschluss, Soll-Ist (Backend und Oberfläche) | F2b |
| **F6** | Rücklagen-Liste § 62 AO (niedrige Priorität) | F2b, R8 |

**Etappe 3 „Paket“** – Kern-Jobs zuerst, K-F3 vorrangig (einziger mit fachlichem Nutzen):

| Job | Inhalt | Voraussetzung |
|---|---|---|
| **K-F3** | Kern/SDK: `vos-ledger.v1` (Schema mit `epoch`/`head`, `provides.ledger` mit `personal`, `core.ledger.read`, Rückweg mit Weiterleitung, Zeitlimit, Größen, Schema-Prüfung, Zählung im Prüfprotokoll), `sdk/vosconform` für Quellen | – |
| **K-F1** | Kern: `provides.group` im Schema, feste Gruppenliste, `groups` in der Leiste (Filter nach Modul-Sichtbarkeit), Kachel „Finanzen“, Ereignis `vos-topbar-groups`, `nav.v1` mit `group`, Browserprüfung | – |
| **K-F2a** | Supervisor: `packages.json` und signierte `vereinos-packages.json`, Pakete in `GET /v1/catalog` | K-F1 |
| **K-F2b** | Kern: ein Zustimmungsdialog für ein Paket, Aufträge nacheinander, Fortschritt, „Rest erneut versuchen“, Prüfprotokoll mit Paket-Kennung | K-F2a |
| **K-F2c** | Kern: Karte „Finanzen einrichten“ auf dem Schreibtisch, Benachrichtigungsarten unter „Finanzen“ | K-F2b |
| **F9** | `finanzen` meldet `provides.group` an (Seite „Kassenbuch“, Mindest-Kernversion im Release-Hinweis); `core.ledger.read` erst mit F8 | K-F1 |
| **F8** | `core.ledger.read` im Manifest von `finanzen`; Eingangskorb: Quellen mit Stichtag, Cursor/`epoch`, Vorschläge, Revisionen, Konflikte, Doppelbuchungs-Warnung, Abstimmung über IDs in der Prüfseite; Oberfläche | F9, F4b |
| **B9 / S7 / EA7** | Quellen: Feed-Tabelle, `GET /vos/ledger` und `/ids` nach Tabelle 3.3, `provides.ledger`, Rollenvorschläge `kassenpruefer`/`vorstand`, `provides.group` – je ein Job, eine Zustimmung | K-F3, K-F1; EA7 nach EA2; R9 |
| **X2** | `sdk/voscamt`: CAMT.053 und CSV-Profile, `LineKey`, Golden-Files, Grenzen | – |
| **B8** | `beitraege`: Zahlungsabgleich mit eigenem Upload über `sdk/voscamt`, Vorschlag und Bestätigung, Zahlung mit `line_key`; Feed-Eintrag je Bankzeile | X2, B9 |
| **F7a** | Kontoabgleich Backend: Import, `line_key`, Salden, Vorschläge (a)–(c), eine Bankzeile = höchstens eine Buchung, Verknüpfung von B8-Einträgen, Konflikt bei abweichender Kategorie, Leerung der Felder | X2, F8, R14 |
| **F7b** | Oberfläche Kontoabgleich und Regeln | F7a |

F7a ohne F8 ist möglich (nur Vorschläge (b) und (c)), falls dem Pilotverein der Abgleich wichtiger ist als der Eingangskorb.

**Später:** Belege als Datei, DATEV, SKR 42/49, Umsatzsteuer bei Wegfall der Kleinunternehmerregelung, Mittelverwendungsrechnung, Geltungsbereich für Modul-Rechte im Kern, `imkerei` als Quelle, weitere Gruppen.

## 11. Entscheidungen

| # | Frage | Entscheidung | Status |
|---|---|---|---|
| E1 | Lieferweg der Nebenbücher | Pull über den Kern (`vos-ledger.v1`), Kern zustandslos, Mensch bestätigt | entschieden vom Maintainer am 2026-11-24 |
| E2 | Kontoauszug und B8 | B8 bleibt mit eigenem Upload in `beitraege`; Kasse hat eigenen Abgleich; gemeinsamer `line_key`, eine Bankzeile höchstens eine Buchung (3.4) | entschieden vom Maintainer am 2026-11-24 |
| E3 | Personenbezug im Vertrag | keine direkten Identifikatoren; Einzelposten als pseudonym gekennzeichnet (`personal`) | entschieden vom Maintainer am 2026-11-24 |
| E4 | Aufbewahrung Kassenbuch | einheitlich 10 Jahre für alles; Prüfpunkt R2 bleibt, ergibt er 8 Jahre für Belege, wird die Frist gesenkt | entschieden vom Maintainer am 2026-11-24 |
| E5 | Abteilungskassierer | `finanzen.teilkasse` mit Zuordnung im Modul, fail-closed | entschieden vom Maintainer am 2026-11-24 |
| E6 | Vier-Augen | optional, Vorgabe aus; Wiederöffnen immer mit zwei Personen | entschieden vom Maintainer am 2026-11-24 |
| E7 | Gruppen und Pakete | Gruppen-IDs legt der Kern fest; Pakete in eigener Datei | entschieden vom Maintainer am 2026-11-24 |
| E8 | Bereich Pflicht | ja, auch unterhalb der WGB-Grenze; Umbuchungen ohne Bereich | entschieden vom Maintainer am 2026-11-24 |
| E9 | Geschäftsjahr | Kalenderjahr | entschieden vom Maintainer am 2026-11-24 |
| E10 | Umsatzsteuer | Verein ist Kleinunternehmer: keine USt-Felder, Ampel § 19 UStG | entschieden vom Maintainer am 2026-11-24 |
| E11 | Name | Modul „Vereinskasse“ (`finanzen`), Gruppe und Paket „Finanzen“ | entschieden vom Maintainer am 2026-11-24 |
| E12 | Belege als Datei | nein im ersten Schritt | entschieden vom Maintainer am 2026-11-24 |
| E13 | Theke | offene Ladenkasse mit Tageslosung aus der Zählung; **keine Einzelverkaufserfassung** (vermeidet § 146a AO/KassenSichV) | entschieden vom Maintainer am 2026-11-24 |
| E14 | Etappen | Etappe 1 „Jahresbericht 2026“ als eigenes Release Ende Januar 2027; Kassenprüfung 2026 auf Papier; Abschluss und Prüfvermerk in Etappe 2 | entschieden vom Maintainer am 2026-11-24 |
| E15 | Zweite Person beim Wiederöffnen | jedes andere Konto mit `finanzen.abschliessen` oder `finanzen.bestaetigen` (Vorstand) | entschieden vom Maintainer am 2026-11-24 |
| E16 | Abwärtsverträglichkeit | Pakete in eigener Datei; `group`/`ledger` erst nach den Kern-Jobs im Manifest; Auslieferung nur mit passendem Kern bzw. neuem Katalogformat | entschieden vom Maintainer am 2026-11-24 |
| E17 | Altbestand | CSV-Import aus Excel (F1c) in jedes offene Jahr, Muster `spenden` S1c | entschieden vom Maintainer am 2026-11-24 |

## 12. Offene Fragen an den Maintainer

Keine. Der Maintainer hat am 2026-11-24 alle Entscheidungen freigegeben: Pull über den Kern (E1), B8 mit eigenem Upload und gemeinsamem `line_key` (E2), Kalenderjahr (E9), Kleinunternehmer (E10), Import aus Excel/CSV (E17), Aufbewahrung vorerst einheitlich 10 Jahre (E4) und die Theke als offene Ladenkasse mit Tageslosung (E13). Vorbedingung von F1c bleibt eine Beispieldatei des Excel-Kassenbuchs mit erfundenen Werten (Spaltenköpfe, Konten, Kategorien). Die Mensch-Prüfpunkte R1–R16 (Abschnitt 8) bleiben vor dem Merge der genannten Jobs bestehen.

## 13. Abhängigkeiten zu bestehenden Konzepten

- `konzept-beitraege.md` („keine Kasse“) und `konzept-spenden.md` („Buchhaltung … CSV“) bleiben richtig: Die Module werden nicht zur Buchhaltung, sie liefern zusätzlich Vorschläge; die CSV-Exporte bleiben.
- B8 im Backlog: Voraussetzung X2 und B9 ergänzen, Zahlung mit `line_key`.
- `konzept-spenden.md` K-C (`waiver.v1`) kann später die Weiterleitung aus K-F3 nutzen.
- `docs/architektur.md` Abschnitt 5 nennt nach K-F3 `vos-ledger.v1` als ersten Vertrag zwischen Modulen; `sdk/nav.md` und `sdk/topbar.md` bekommen nach K-F1 die Gruppen.

## 14. Quellen (abgerufen 2026-11-24, nicht geprüft)

- CMS, Vereinfachungen im Gemeinnützigkeitsrecht 2026: https://cms.law/de/deu/legal-updates/vereinfachungen-im-gemeinnuetzigkeitsrecht-zum-jahr-2026
- KPMG, StÄndG 2025 (§ 64 Abs. 3, § 55 Abs. 1 Nr. 5, § 67a AO, § 23a UStG, BGBl. I 2025 Nr. 363): https://kpmg.com/de/de/themen/2025/12/staendg2025-zustimmung-br.html; EY Steuernachrichten KW 49/2025: https://www.ey.com/content/dam/ey-unified-site/ey-com/de-de/technical/steuernachrichten/documents/ey-steuernachrichten-kw49-staendg2025-gesetzesbeschluss-04-12-2025.pdf
- § 147 AO: https://www.gesetze-im-internet.de/ao_1977/__147.html; Buchungsbelege 8 Jahre seit 2025: https://www.firma.de/aufbewahrungsfristen/
- § 19 UStG, Verein als Kleinunternehmer: https://www.vibss.de/vereinsmanagement/steuern/koerperschaft-gewerbe-und-umsatzsteuer/der-verein-als-kleinunternehmer
- § 62 AO, Rücklagen und Nachholung: https://lxgesetze.de/ao/62; https://www.iww.de/vb/gemeinnuetzigkeitsrecht/ruecklagen-im-verein-diese-aenderungen-bei-freien-ruecklagen-und-vermoegenszufuehrungen-sollten-sie-kennen-f65468
- GoBD, Zeitgerechtigkeit: https://www.ihk-muenchen.de/ratgeber/steuern/finanzverwaltung/grundsaetze-elektronische-buchfuehrung-gobd; https://www.lfst.bayern.de/fileadmin/RESSOURCEN/INFORMATIONEN/Steuerinfos/Weitere_Themen/Aussenpruefung/2019-11-28-GoBD-1.pdf
- Nicht abgerufen, ausdrücklich zu prüfen: § 63 Abs. 3, § 141, § 146, § 146a AO, Kassenbericht bei offener Ladenkasse (R3), Einordnung des Kassenbuchs (R2), unbare Vorgänge (R9), E-Rechnung (R14).

## 15. Review 2026-11-24: eingearbeitet

Grundlage: unabhängiges Gegenlesen vom 2026-11-24 (6 hoch, 8 mittel, 7 niedrig) und die Antworten des Maintainers vom 2026-11-24.

- **Hoch:** A1 Additivität präzisiert, eigene Paketdatei, `group`/`ledger` erst nach K-F1/K-F3 mit eigenem Job F9, Auslieferung nur mit passendem Kern bzw. `format: 2` (3.2, E16). A2 Stichtag je Quelle, `before_cutoff`, keine Sammelübernahme für gesperrte Jahre, Doppelbuchungs-Warnung (3.3). D1 „keine direkten Identifikatoren“, `personal` je Art, Verzeichnis und Erase beider Module, Zusammenfassen von Rücklastschriften (3.3, 7). R-A Theke als offene Ladenkasse mit Tageslosung, keine Einzelverkäufe, R3 ergänzt (E13). E1 drei Etappen, Etappe 1 als eigenes Release, F1c für jedes offene Jahr (E14). J1 F1b, F3, K-F2 geteilt, F1a-ii ausgelagert.
- **Mittel:** A3 `epoch`/`head`, `AUTOINCREMENT`, Inhalts-Hash, Konflikte. A4 Gruppen aus dem Ereignis der Leiste, Filter nach Modul-Sichtbarkeit, Kachel auf die erste sichtbare Seite. A5 Rollenvorschläge je Modul, gebündelt mit der Ledger-Änderung. R-B § 67a AO (R15, Ampel), § 23a UStG in R11, Zeitgerechtigkeit mit Entwurfsfristen und `late`, Excel-Original (R16), E-Rechnungen in R14, Rücklagen-Nachholung in R8, F6 niedrig. E2 Konto-Vorgaben, Bereichs-Chip, Import ohne Bereichsspalte über Kategorie-Zuordnung, Vorlage ≤ 20. D2 `approvals`, `audit_drafts`/`audit_signatures`. D3 Wiederöffnen mit `finanzen.bestaetigen` (E15). J2 F4d Vier-Augen, Verfahrensdoku ab F1b-i, F9, Rollenvorschläge in B9/S7/EA7, Stichtag in F8, Hinweis F7a ohne F8.
- **Niedrig, übernommen:** A6 Abruf nacheinander, `limit ≤ 200`, Abstimmung über IDs statt Jahressummen, Fehlerbild bei `502`. A7 Formulierung zur Modulliste, `bank_lines.account_id`, `accounts.default_area`, Frist `ledger_inbox`, Berechtigungsliste. R-C in R2 gefragt, Prüfvermerk über lit. f begründet. R-D Bruttobasis der WGB-Ampel festgeschrieben; Kleinunternehmer-Ampel ohne Bereinigung, weil keine USt-Felder (E10). E3 Einrichtung gekürzt. D4 Monatsanker. D5 Leerung spätestens nach 12 Monaten, Namen nur mit `finanzen.buchen`. D6 Teilkasse ohne Jahresübersicht, `auditor_is_bookkeeper` für Importe und Kontoänderungen, Zeuge darf prüfen, Hinweis bei besessenem Buchungsrecht. J3 K-F3 vorrangig.
- **Durch den Maintainer geändert:** E2 des Reviews („B8 ruhen lassen“) ist überholt – B8 bleibt mit eigenem Upload; Doppelzählung verhindert der gemeinsame `line_key` (3.4).
- **Nicht oder anders übernommen:** A4 – die Alternative „Leck als Restrisiko in `topbar.md`“ nicht gewählt, weil der Filter nach Modul-Sichtbarkeit nichts Neues verrät. D3 – statt „Vorstandskonto mit `finanzen.lesen` und ausdrücklicher Bestätigung“ ein eigenes Recht `finanzen.bestaetigen`, damit die Zweitbestätigung im Rollen-Editor sichtbar und entziehbar ist. K-F1 nicht geteilt: Mit der Übernahme aus dem Ereignis der Leiste fällt der eigene Abruf und CORS-Weg weg; das hält den Job unter 12 AK. R-C – Fristen nicht vorab differenziert, sondern 10 Jahre bis zur Prüfung R2 (vom Review als vertretbar bezeichnet).
