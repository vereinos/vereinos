# UI-Review Runde 2

Gesehen: `web/finanzen/src/pages/audit-reconciliation.tsx` (Stand 388c6d12) und unter `.cache/browsercheck/20261201T162101Z/screenshots/finanzen/pruefung/` je mobile-hell und mobile-dunkel `kassenprufung/03-abstimmung-gesamturteil`, `04-abstimmung-nicht-im-prufbericht`, `05-abstimmung-spenden-noch-offen`, `06-abstimmung-ehrenamt-weicht-ab`, `07-abstimmung-ehrenamt-fehlt-in-der-kasse`, `08-abstimmung-beitrage-nicht-erreichbar`, dazu `desktop-hell/kassenprufung/03-abstimmung-mit-den-quellen`. (Die Ordner heißen direkt `mobile-hell/` usw., ohne Projektebene.)

## Runde-1-Befunde
1. Grüner Haken neben Abweichung – behoben. `sourceFinding` (Z. 44-50) vergibt den Haken nur bei `clean`. Foto 05 (Spenden, 11 offen): neutrale Zeile „Antwort vollständig“, darunter Uhr mit „Noch nicht alles abgeholt oder entschieden“. Foto 06/07 (Ehrenamt): rotes Ausrufezeichen plus Text „Kasse und Quelle weichen ab“, zusätzlich Symbol an „fehlt in der Kasse“. Foto 08 (Beiträge): neutrales Warndreieck mit „nicht erreichbar“, nicht rot. Jeder Zustand hat Symbol und Text, nicht nur Farbe. Hell und dunkel lesbar: Rot hell dunkelrot auf hellem Grund, dunkel hellrosa auf dunklem Grund (text-error-Token), Symbole in beiden Themen deutlich über 3:1.
2. Ansage fürs Ergebnis – behoben. Z. 125 `role="status" aria-live="polite"` steht dauerhaft außerhalb der Zweige und enthält Ladehinweis und Urteil. Z. 135 `aria-busy={q.isFetching}` am Ergebnisbereich. Fehler behalten `role="alert"`. Korrekt, beim Laden lesen Screenreader den Ladehinweis, danach das Urteil.
3. „Achtung“ entfernt – ja. Foto 03: Urteil ohne Präfix, rot nur bei Abweichung. Die Zusatzzeile „Außerdem hat nicht jede Quelle vollständig geantwortet“ ist sachlich.
4. Zweispaltig ab md – ja (Z. 157), Foto desktop-hell: Bezeichnung und Zahl liegen höchstens etwa 500 px auseinander.
5. Bündigkeit – ja. „Hilfe zur Abstimmung“ und „Erneut abgleichen“ fluchten mit dem Text (Fotos 03, 05).

## Befunde
1. [niedrig] Foto desktop-hell 03 / audit-reconciliation.tsx:157 – `items-start` im Zweispaltenraster lässt links neben der hohen Karte „Ehrenamt“ eine große Lücke (kurze Karte „Beiträge“), „Spenden“ rutscht in die zweite Zeile. Wirkt unruhig. → Optional zwei Spalten mit `columns-2`/Masonry oder Karten gleich hoch (`items-stretch`) bzw. nicht erreichbare Quellen ans Ende sortieren.
2. [niedrig] Fotos mobile 03-08 – Die Karte ist am Handy deutlich länger (Kasten „Stand der Abstimmung“, Erklärsatz und Link je Gruppe, Stichtag). Sie bleibt ruhig: das Urteil steht oben, Links sind min-h-12 und unterstrichen (Zielhöhe ≥ 48 px, im Foto mit Abstand zueinander), kein Seitenrollen erkennbar, Zahlenzeile bricht nicht. Kein Handlungsbedarf. Der Abstand unter der Überschrift „Hilfe zur Abstimmung“ ist etwas groß (Z. 81/85, min-h des HelpLink).
3. [niedrig] Fotos 07 und 08 sind nahezu identisch zueinander (gleicher Ausschnitt, dazu 06 um 30 px verschoben). Sie belegen jeweils „nicht erreichbar“ und „Ehrenamt“ gleichzeitig; als Beleg ausreichend, die Fotonamen führen aber in die Irre (07 zeigt vor allem Beiträge).
4. [niedrig] Nicht fotografiert: Ladezustand, 429, Finnisch/Chinesisch/Griechisch (siehe Runde 1, am Code unverändert tragfähig mit break-words/min-w-0).

Urteil: OK
