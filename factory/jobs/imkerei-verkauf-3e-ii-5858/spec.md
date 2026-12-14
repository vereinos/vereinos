# Imkerei 3e-ii: Verkauf in der Oberfläche (Schnellverkauf offline, Liste, Kunden, Preise, Auswertung)

## Ziel
Hobbyimkerinnen und -imker (über 98 %) haben seit 3e-i ein Verkaufs-Backend, können es aber nicht bedienen. Danach verkaufen sie am Hoftor oder auf dem Markt mit dem Handy, auch ohne Netz, mit wenigen großen Knöpfen. Sie sehen ihre Verkäufe, stornieren mit Rückfrage, pflegen Preise und Kunden und sehen eine einfache Auswertung. Der Schalter „gewerblich“ erklärt die Aufbewahrungsfrist verständlich.

## Umfang
- **Menü und Rechte** (`web/imkerei/src/lib/nav.ts`, `app.tsx`): Der Eintrag „Verkauf“ (Recht `imkerei.verkauf`) mit Unterseiten unter `/sales`: Schnellverkauf (`/sales`), Verkäufe (`/sales/list`, `/sales/:id`), Kunden (`/sales/customers`, `/sales/customers/:id`), Preise (`/sales/prices`), Auswertung (`/sales/report`), Einstellungen (`/sales/settings`). Ein Konto, das nur `imkerei.verkauf` hat, landet auf `/` beim Schnellverkauf und sieht nur „Verkauf“. Snapshots von Ständen und Runden lädt die Oberfläche nur mit dem Leserecht.
- **Backend: `GET /api/me` auch für den Verkauf** (`internal/api/server.go`): Die Route lässt jede Sitzung mit `staende.lesen`, `helfen` oder `verkauf` zu, ohne eines davon `403` wie bisher. Begründung: `me` liefert nur Name, Rechte, Kern-Adresse, Konto-Hash für die Warteschlange und die Karten-/Geocoder-Konfiguration, also keine Stand- oder Verkaufsdaten. Ohne `me` startet die Oberfläche nicht. Umgesetzt als eigene kleine Prüfung „eines der Modulrechte“. `apiWith` und `helperRoutes` bleiben sonst unverändert.
- **Backend: Kleinkram aus 3e-i** (`store/sales.go`, `api/sales.go`):
  - Die `clientId`-Wiederholung wird vor `checkSale` erkannt: Gleicher Fingerabdruck ergibt `200` mit dem Verkauf, auch wenn das Datum inzwischen älter als 14 Tage ist. Anderer Inhalt ergibt `409`. Die Prüfungen gelten nur für neue Verkäufe.
  - `GET /api/sales` und `/csv`: Ohne `from` gilt heute − 365 Tage, ohne `to` heute. Die Liste liefert höchstens 1000 Verkäufe (die neuesten). Ist die Grenze erreicht, steht in der Antwort der Header `X-Imkerei-Truncated: 1`. Die CSV erlaubt höchstens 366 Tage, sonst `400`.
  - Neu ist `GET /api/sales/summary?year=JJJJ` (Recht `verkauf`): Der Server summiert je Monat, Kanal und Zahlart die Anzahl der Belege, brutto und USt in Cent, Stornos negativ eingerechnet, mit Überlaufprüfung. Das Jahr zählt in `VOS_TIMEZONE`.
- **Schnellverkauf** (`pages/sales/quick-sale.tsx`), am Handy zuerst:
  - Eine Kachel je verkaufbarer Fertigware aus `GET /api/sales/products` mit Name, Preis und Bestand. Ein Tippen zählt +1, daneben gibt es −. Darunter stehen die Summe (Anzeige; der Server rechnet verbindlich), die Zahlart **Bar** (`CASH`) oder **Unbar** (`CARD`), der Kanal (Vorgabe Hoftor, die letzte Wahl merkt sich das Gerät, `GIFT`/`OWN_USE` setzen `NONE`) und optional ein Kunde (nur online; `RESELLER` braucht einen) und dann „Verkaufen“.
  - Ist die Menge größer als der Bestand, erscheint ein Warnhinweis, aber keine Sperre. `stockWarnings` der Antwort werden angezeigt. Danach kommt eine Bon-Ansicht mit Belegnummer (offline: „Nummer folgt beim Abgleich“).
  - Die Oberfläche sendet immer `date` (Tag der Eingabe) und `unitPriceCents` (den angezeigten Preis), damit ein Offline-Verkauf genau so gebucht wird, wie er kassiert wurde.
- **Offline** (`lib/queue.ts`, `save.ts`, `sync.ts`, `pages/queue.tsx`): Die neue Art `sale.create` mit `clientId` = Befehls-ID, Gruppe `sale`. Fristen und Kontobindung gelten wie bei Durchsichten (14 Tage, `MAX_ENTRIES`). Die Produkte liegen als Snapshot `sales.products` (7 Tage) auf dem Gerät. Die Warteschlange zeigt „Verkauf: n Positionen, Summe“, ohne Kundendaten. Kunden, Preise, Storno, Einstellungen und Auswertung gibt es nur online (mit `offline-reason`).
- **Verkaufsliste** (`pages/sales/sale-list.tsx`, `sale-detail.tsx`):
  - Die Liste hat Filter für Zeitraum (Vorgabe: dieser Monat), Kanal und Zahlart (die letzten beiden filtern im Client) und einen Hinweis, wenn sie gekürzt ist. Je Beleg zeigt sie Nummer, Datum, Kanal, Zahlart, Summe, Käufer oder „anonym“ und „storniert durch / Storno von“.
  - Das Detail zeigt Positionen mit Los, USt je Satz und „Stornieren“ mit Rückfrage („Es entsteht ein Gegenbeleg, die Ware geht zurück ins Lager. Das lässt sich nicht rückgängig machen.“). Ein `409` erscheint als verständlicher Text.
  - Dazu kommt ein Link „CSV herunterladen“ für den gewählten Zeitraum.
- **Kunden** (`pages/sales/customers.tsx`, `customer-detail.tsx`): Liste, anlegen, ändern, „Daten exportieren“ (JSON-Download von `/export`) und „Löschen“. Der Löschdialog nennt vorher die Folgen, danach mit Zahlen aus der Antwort: „Name und Anschrift bleiben in X Verkäufen bis <Datum> erhalten (Rückverfolgung, bei gewerblich auch Steuerrecht). Kontaktdaten und Notizen werden gelöscht.“ Dazu der Hinweis auf die automatische Löschung (`deleteAfter`). Das Notizfeld weist darauf hin, keine sensiblen Angaben zu machen.
- **Preise** (`pages/sales/prices.tsx`): Je Fertigware Bruttopreis in € und Steuersatz (Auswahl 0/7/19 % oder frei, 0–27 %), Speichern über `PUT /api/sales/products/{itemId}`. Die Vorgabe ist 7 % bei Honig und 19 % bei Sonstigem, gut sichtbar mit „bitte prüfen“.
- **Einstellungen** (`pages/sales/settings.tsx`): Der Schalter „Ich verkaufe gewerblich“ mit Erklärung: Hobby 3 Jahre (Rückverfolgung), gewerblich 10 Jahre (Steuerrecht), jeweils ab Ende des Belegjahres. Die Frist gilt für neue Verkäufe, geschriebene behalten ihre. Bei Unsicherheit verweist der Text auf die Steuerberatung.
- **Auswertung** (`pages/sales/report.tsx`): Jahreswahl, drei schlichte Tabellen (je Monat, je Kanal, je Zahlart) mit Anzahl, brutto und USt, ohne Diagramm-Bibliothek.
- **Rückverfolgung** (`pages/honey/lot-detail.tsx`): Der Abschnitt „Verkäufe“ aus `GET /api/sales/trace?lot=` erscheint nur mit `imkerei.verkauf`. Er zeigt Datum, Beleg, Menge, Käufer-Kopie oder „anonym“ und den Storno-Bezug. Gewerbliche Abnehmer sind hervorgehoben (Kanal `RESELLER`).
- **Einrichtungsassistent** (`pages/sales/setup-wizard.tsx`): Er erscheint im Schnellverkauf, solange keine Fertigware einen Preis hat. Schritt 1 Preise, Schritt 2 Schalter „gewerblich“.
- **Texte** in `locales/de.json` und `en.json`. Für die übrigen Sprachen wie bisher (`scripts/i18ncheck`).
- **Tests**: vitest neben den Seiten. Neuer Browser-Ablauf `web/e2e/flows/imkerei/verkauf.spec.ts` (online verkaufen, offline verkaufen und abgleichen, Storno, Kunde löschen). Go-Tests zu den Backend-Punkten.
- **Doku und Version**:
  - README-Abschnitt „Verkauf“ um die Bedienung ergänzen, `docs/konzept-imkerei-etappe3.md` Abschnitt 10 nachziehen.
  - `module.json` auf `2026.11.17` setzen, den Pin in `mcptool_test.go` nachziehen. `packaging/module-images.json` ist leer, dort ist nichts zu entfernen.
  - Der parallele Job 3b-ii ändert `nav.ts` und `locales` ebenfalls. Beim Merge sind beide Seiten zu behalten.

## Nicht im Umfang
DATEV-Export (3e-iii). Rechnungen, Kasse, Kassenbericht, Prüfkette. Verkaufsteil in Druck und CSV der Rückverfolgung. Kunden offline. Freie Positionen ohne Lagerposten. Los-Auswahl im Schnellverkauf (Server verteilt nach FIFO). Diagramme in der Auswertung. Preise in der Lager-Ansicht.

## Akzeptanzkriterien
1. Go: Eine Sitzung mit nur `verkauf` bekommt bei `GET /api/me` `200`, eine mit nur `helfen` weiterhin `200`, eine ohne Modulrecht `403`. Der Rollen-Tabellentest aus 3e-i bleibt grün.
2. Go: Ein Verkauf mit `clientId`, gesendet am Tag X, wird am Tag X+20 (Testuhr) erneut gesendet. Mit gleichem Inhalt ergibt das `200` mit gleicher ID und Belegnummer, mit anderem Inhalt `409`. Ein neuer Verkauf mit Datum X+20−15 ergibt weiterhin `400`.
3. Go: `GET /api/sales` ohne Zeitraum liefert nur die letzten 365 Tage. Bei 1001 Verkäufen kommen 1000 mit `X-Imkerei-Truncated: 1`. Die CSV mit 367 Tagen ergibt `400`. `summary?year=2026` stimmt im Tabellentest mit Storno, zwei Kanälen und zwei Sätzen und ist für fremde Konten leer. Ohne `verkauf` gibt es `403`.
4. vitest/Browser: Ein Konto nur mit `verkauf` startet auf dem Schnellverkauf, sieht nur „Verkauf“ und erzeugt keine `403` in der Konsole. Ein Konto ohne `verkauf` sieht weder den Menüpunkt noch den Abschnitt „Verkäufe“ an der Charge.
5. Schnellverkauf online bei 360 px: 2 × Honig plus 1 × Sonstiges, Unbar, „Verkaufen“. Der Bon zeigt `B2026-…` und die Summe des Servers, der Bestand auf der Kachel sinkt. Bei Menge über Bestand erscheint eine Warnung, und der Verkauf gelingt.
6. Offline (Browser-Ablauf mit `vos.offline(true)`): Zwei Verkäufe landen in der Warteschlange („Nummer folgt“). Nach dem Wiederverbinden haben sie Belegnummern und stehen in der Liste. Ein doppelt gesendeter Eintrag erzeugt keinen zweiten Beleg. Kundenwahl, Storno und Preise zeigen offline den Grund statt einer Aktion.
7. Liste und Storno: Der Filter nach Monat und Zahlart wirkt. „Stornieren“ fragt nach, und erst „Stornieren“ im Dialog legt den Gegenbeleg an. Danach zeigen beide Belege den Bezug, und der Knopf fehlt an beiden.
8. Kunden: Anlegen, ändern, Export (Datei enthält Stammsatz und Käufer-Kopien) und Löschen gelingen. Der Dialog zeigt Anzahl und Datum aus der Antwort. Ein Verkauf an den gelöschten Kunden zeigt weiter Name und Anschrift.
9. Preise und Assistent: Ohne Preise öffnet der Schnellverkauf den Assistenten. „Später“ schließt ihn bis zum nächsten Aufruf, „Jetzt nicht“ bis zum nächsten Tag (`localStorage`, nur ein Zeitstempel). Gespeicherte Preise und Sätze erscheinen auf den Kacheln, die Vorgabe zeigt „bitte prüfen“.
10. Einstellungen: Der Schalter speichert über `PUT /api/sales/settings`. Die Erklärung nennt 3 und 10 Jahre und dass geschriebene Verkäufe ihre Frist behalten (vitest de und en).
11. Auswertung und Rückverfolgung: Die drei Tabellen zeigen die Werte von `summary`. An einer Charge mit Verkauf an einen `RESELLER`-Kunden erscheinen dessen Name (hervorgehoben), ein anonymer Verkauf als „anonym“ und ein Storno.
12. `./scripts/browsercheck --flow imkerei/verkauf` ist grün (360 px und Desktop, hell und dunkel, CSP, Konsole, axe). `./scripts/check` ist grün, inklusive i18ncheck und `vos module validate`.

## Sicherheit & Datenschutz
- Alle neuen Seiten sind über `imkerei.verkauf` sichtbar. Entscheiden tut nur der Server (alle Routen `apiRight(RightSales, …)`). `GET /api/me` öffnet keine Daten, `summary` ist auf `owner_sub` begrenzt. Helfer und Gäste bekommen weiterhin `403`.
- **Warteschlange**: Offline liegen nur anonyme Verkäufe (Posten-ID, Menge, Preis, Kanal, Zahlart, Datum). Es gibt dort keine Kundendaten, die Kontobindung gilt, und nach 14 Tagen wird gelöscht. Ein `401` leert die Entwürfe wie bisher. Der Produkt-Snapshot enthält keine Personendaten.
- Kundendaten erscheinen nur online und nicht in der Warteschlangen-Anzeige, in Logs oder in `localStorage`. Das Gerät merkt sich nur den letzten Kanal und den Zeitstempel für „Jetzt nicht“.
- Fristen unverändert aus 3e-i: Käufer-Kopie 3/10 Jahre ab Jahresende, Kundenstamm 3 Jahre nach letztem Verkauf. Die Oberfläche erklärt sie, ändert sie aber nicht.
- Der Export erfolgt als Download aus derselben Origin, ohne `dangerouslySetInnerHTML`. Die CSV behält den Zellschutz aus 3e-i.

## Bedienung
- Material-3-Tokens aus `web/ui`, keine festen Farben. Kacheln sind mindestens 48 px hoch, Summe und „Verkaufen“ bleiben am Handy unten sichtbar.
- Der Assistent hat „Später“ und „Jetzt nicht“. Alle Texte laufen über i18n (de und en als Quelle). Beträge werden mit `Intl.NumberFormat` (EUR) formatiert, Eingaben akzeptieren Komma und Punkt.
- Fehlertexte sind verständlich, zum Beispiel „Dieser Verkauf ist schon storniert.“ statt eines Statuscodes.

## Vorbild
Stockkarte `apps/frontend` Verkauf (Kacheln je Artikel, Kunden-Liste). Übernommen werden Kachel-Raster und Kundenformular. Anders als dort gibt es kein Bearbeiten von Verkäufen (nur Storno), und die Offline-Warteschlange mit `clientId` ist die bestehende der Imkerei.

## Später
- 3e-iii DATEV-Buchungsstapel (CARD und TRANSFER gehen dort auf das Bankkonto).
- Verkaufsteil in Druck und CSV der Rückverfolgung. Los-Auswahl und Rabatt im Schnellverkauf. Kunden offline auswählbar. Diagramme in der Auswertung.
