# UI-Review Runde 1

Grundlage: Diff `main...HEAD` (4dc79913, 909688b9, 9ff3b004), Browserbericht `.cache/browsercheck/20261207T102554Z` (160/160 grün, axe ohne Befund, CSP unverändert, kein waagrechtes Scrollen bei 360 px). Ich habe die Screenshots für Übersicht, Fortschritt, Katalog, Updates, Detailseite und „Alle Module sichern“ angesehen, jeweils mobil hell und Desktop dunkel.

Geprüft und in Ordnung:
- **Material 3:** In den neuen Komponenten stehen nur Tokens (`bg-surface-container*`, `*-container`/`on-*`, `text-title-*`/`body-*`/`label-*`, `rounded-small/medium/large`). Es gibt keine festen Farben. Das einzige `style` ist die dynamische Breite des Speicherbalkens, die aus der alten Seite übernommen wurde. `Button`, `ActionMenu`, `Dialog`, `HelpLink` und `wrapButtonClass` werden wiederverwendet.
- **Reiter:** Die Reiter folgen dem WAI-ARIA-Muster: `tablist`/`tab`/`tabpanel`, `aria-selected`, roving tabindex, Pfeiltasten sowie Home/End mit sofortiger Auswahl. Das Panel ist fokussierbar. Der Fokusrahmen ist sichtbar, und die Reiter sind mindestens 48 px hoch. Der Punkt bei „Updates • n“ hat ein eigenes `aria-label`, und der aktive Reiter ist nicht nur an der Farbe erkennbar, sondern auch am Unterstrich.
- **Karten und Detailseite:** Die Zustands-Chips zeigen Symbol und Text, sind also nicht nur über die Farbe lesbar. Gesperrte Aktionen sind `aria-disabled` und haben einen Grund per `aria-describedby`. „Technische Angaben“ ist ein `<details>`, das beim Öffnen zugeklappt ist, mit einem `summary` von mindestens 48 px. Der Zurück-Link hat mindestens 48 px. Die Abschnitte haben `h2` unter dem `h1`.
- **360 px:** Reiterbeschriftungen, Katalogkarten, Updates-Liste, Detailseite und der Abschnitt auf der Datensicherung brechen sauber um. Bei Gesperrtem steht am Ort ein Satz („Sichern geht am Computer.“). Auf dem Desktop stehen die Karten zweispaltig.
- **Hell/Dunkel:** Beide Themen sind über Container/On-Container-Paare gelöst. axe meldet in allen vier Projekten keinen Kontrastbefund.
- **Sprachen:** `wrap-anywhere` steht an Namen, Kurzbeschreibungen und Reitern. Die Reiter mit `flex-1` brechen bei langen Übersetzungen um, statt überzulaufen.
- **PWA:** Keine externen Ressourcen, Schriften oder CDNs.

## Befunde
1. [niedrig] web/app/src/components/module-job-bar.tsx:565 – `elapsed()` zeigt bei altem oder hängendem `startedAt` riesige Werte. Im Screenshot `module-aktionen/*/04-fortschritt.png` steht „seit 625:27:47“; das ist zwar Testdaten-Zeit, kann aber auch bei einem verwaisten Auftrag so erscheinen. → Ab einer Stunde gröber anzeigen („seit über einer Stunde“) oder in den Fixtures ein frisches `startedAt` setzen.
2. [niedrig] web/app/src/pages/admin-modules.tsx:642 – Auf der Detailseite steht der Symbolknopf „Aktualisieren“ allein unter „Technische Angaben“ und wirkt verwaist (`06-detailseite.png`, Desktop). → Ihn wie auf der Übersicht in den Kopf neben den Namen setzen oder neben den Zurück-Link.
3. [niedrig] web/app/src/components/module-card.tsx:420–428 – Auf der mobilen Karte gibt es eine auffällige Lücke zwischen Name/Chip und Kurzbeschreibung. Der 48-px-Menüknopf bestimmt die Zeilenhöhe, und `gap-3` kommt noch dazu. → Den Knopf mit negativem Rand (`-my-2 -me-2`) einrücken, damit die Kopfzeile nicht wächst; die Trefferfläche bleibt dabei.
4. [niedrig] web/app/src/components/module-detail.tsx:94 – `aria-labelledby` des `article` zeigt auf das `div` mit `h1` und Zustands-Chip. Der Name des Bereichs wird dadurch „Imkerei angehalten“. Das ist vertretbar, aber uneinheitlich mit der Karte, die auf `h2` zeigt. → Die ID an das `h1` hängen (über `heading(name, id)`).
5. [niedrig] web/app/src/components/tabs.tsx – Das Reiter-Bauteil liegt in `web/app` statt in `web/ui`. Die Spec lässt das offen, für eine Wiederverwendung in Modulen wäre `web/ui` aber der Ort. → Bei der nächsten Nutzung außerhalb der Modulseite nach `web/ui/components` verschieben.

Urteil: OK
