# Build: Browser-Bestätigung Personen (personen-browser-ce53)

## Runde 1
Status: FERTIG
Commits: 8127fdc0f browsercheck: confirm print, 360 px, focus and axe reasons for people
Geändert:
- `web/e2e/flows/core/wer-darf-was.spec.ts` – Desktop: `page.pdf({ preferCSSPageSize: true })`, genau 1 Seite, Breite > Höhe; Handy: kein seitliches Rollen, Liste/Panel/„Drucken“ ganz in der Breite des Viewports, „Drucken“ ≥ 48 px hoch.
- `web/e2e/src/pdf.ts` + `pdf.test.ts` (neu, in `unit` aufgenommen) – `pdfPages(buf)` liest `/Type /Page` und `/MediaBox` (auch geerbt von `/Pages`) ohne neue Abhängigkeit; wirft statt 0 Seiten zu liefern. Liegt in `src/` statt in `flows/core/print.ts`, damit der reine Helfer unter `node --test` geprüft wird.
- `web/e2e/flows/core/abkuerzungen.spec.ts` – Fokus auf `h3` „Aktuelle Leitung“ im Dialog nach dem Passkey (Ernennen in allen vier Projekten, Abberufen nur in desktop-hell, s. u.); `personCopy.open` in mobile-hell mit langem finnischem Text: bricht um (> 1 Zeile), liegt im Viewport, `text-align: start`, kein seitliches Rollen, Text danach zurück; `test.setTimeout(180_000)`.
- `web/e2e/src/check.ts` – axe-„ungeprüft“ je Regel und Grund ein Hinweis (`color-contrast (ungeprüft, bgOverlap): …`); Warten auf Animationen höchstens 1 s je Prüfung (vorher 2 s), vor dem Screenshot und mit dem Rest vor axe, Summe in `animation_ms`.
- `web/e2e/src/findings.ts` – `axeReason` (messageKey, sonst Check-ID, nie der Text) und `undecided`; `RunData.animation_ms`.
- `web/e2e/src/report.ts` + `report.test.ts` – `report.md` zählt „axe ungeprüft je Grund“ und „Warten auf Animationen vor axe“; `mergeRuns` summiert die Wartezeit; 3 neue Tests.
- `web/app/src/components/action-menu.tsx`, `web/topbar/src/topbar.ts`, `web/topbar/src/nav.ts` (+ Tests) – kein `aria-controls` neben `aria-haspopup` (5c).
- `web/topbar/src/topbar.ts`, `styles.ts` (+ `topbar.test.ts`, `web/app/src/app.test.tsx`) – Profilknopf mit Initialen: Name als versteckter Text `.vh` statt `aria-label` (5d).
- `docs/browserpruefung.md` – neuer Abschnitt „axe ungeprüft“ mit den verbleibenden Gründen und Zahlen, Warten auf Animationen beschrieben.

Prüfungen: `./scripts/check` – grün. `./scripts/browsercheck --core` voll – grün, Exit 0, 703 s (Grenze 1200 s), 324 Tests, 204/204 Läufe.

### Ergebnisse je Punkt

| Punkt | Ergebnis |
| --- | --- |
| 1 Druck quer | grün in desktop-hell/-dunkel: 1 Seite, Breite > Höhe. Gegentest (lokal `page: wide` auskommentiert, nicht committet): beide Desktop-Projekte rot mit „landscape: Expected > 792, Received 612“. Das PDF-Auslesen klappt zuverlässig, der Ersatzweg war nicht nötig. |
| 2 360 px | grün in mobile-hell/-dunkel. Screenshots `01-wer-darf-was-auf-dem-handy.png` (hell, dunkel) gesichtet: Kopfleiste, Abteilungswahl, „Drucken“ (Umriss, volle Höhe), offenes Panel „Kassenwart kann:“ mit Schließen, darunter die Liste; nichts abgeschnitten, Kontraste in beiden Schemata unauffällig. |
| 3 Fokus nach Passkey | grün in allen vier Projekten: `h3` „Aktuelle Leitung“ hat den Fokus und liegt im `<dialog>`. Abberufen (DELETE auf die gespielte Route) ebenfalls grün, aber nur in desktop-hell (s. Hinweise). |
| 4 Finnisch | `fi.json` ist leer (`{}`), `OFFERED` ist `['de','en']`, fi ist nicht wählbar und fällt auf en zurück; keine Übersetzung angelegt. Mit dem Ersatztext („Kopioi yhdistyksentoimihenkilöiden käyttöoikeusmäärittelyt jäsenrekisterinhallintajärjestelmästä“, Wörter bis 37 Zeichen) bricht der Knopf in mobile-hell um, bleibt im Viewport, `text-align: start`, kein seitliches Rollen. Kein Produktfehler. |
| 5a Grund | Jeder „ungeprüft“-Hinweis nennt den Grund; `report.md` zählt je Grund. |
| 5b Animationen | höchstens 1 s je Prüfung; Gesamtzuschlag im vollen Lauf 23,7 s über alle 204 Läufe (am meisten `modul-einrichten` je ~2,0 s, `module-aktionen` je 1,1–1,4 s; die meisten Abläufe 0). |
| 5c aria-controls | Befund der Spec traf nicht zu: Die gesteuerten Elemente waren im DOM. axe (4.14, `aria-valid-attr-value`) setzt jedes `aria-controls` neben `aria-haspopup` auf „needs review“ (`controlsWithinPopup`), unabhängig davon, ob die ID existiert. Behoben, indem Menüknöpfe (ActionMenu, Apps, Profil, „Mehr“) nur `aria-haspopup` + `aria-expanded` tragen; das APG-Muster „Menu Button“ braucht `aria-controls` nicht. Voller Lauf: 0. |
| 5d Profilknopf | Die Initialen waren schon `aria-hidden` und der Name begann mit ihnen; axe bewertet aber sichtbaren Text aus einem einzigen Buchstaben („E“) als nicht interpretierbar und lässt `label-content-name-mismatch` offen. Mit Initialen hat der Knopf jetzt kein `aria-label`, der Name ist versteckter Text (`.vh`), damit greift die Regel nicht. Voller Lauf: 0. |
| 5e Rest | Nur noch `color-contrast`: elmPartiallyObscuring 77, elmPartiallyObscured 15, bgOverlap 8, equalRatio 1, nonBmp 1 (verschiedene Hinweise); erklärt in `docs/browserpruefung.md` „axe ungeprüft“, nichts unterdrückt. |

**Akzeptanzkriterium 6, color-contrast < 269:** nicht erreicht, begründet. Vergleichbar gezählt (Prüfschritte mit „color-contrast ungeprüft“ je Ablauf/Projekt/Schritt, nur Abläufe in beiden Läufen): 269 → 265. Die Hinweis-Einträge sind wegen der Aufteilung je Grund nicht direkt vergleichbar (jetzt 277 Einträge, vorher 269 Einträge ohne Grund), und der Lauf hat drei neue Abläufe (`beschreibungen`, `kurzhilfe`, `seitenleiste`). Ursache ist fast immer die Lage der Boxen (`elmPartiallyObscuring`: Textbox ragt über ein Nachbarelement, in beiden Schemata und Breiten), nicht ein halb eingeblendeter Dialog. Das ist keine billige Korrektur; „Kontrast selbst messen“ steht schon unter „Später“ der Spec.

### Dauer vorher/nachher

Einzelläufe `--flow` (die vier Projekte laufen parallel; bei `abkuerzungen` warten sie nacheinander auf einen Passkey und den Auth-Bucket, daher hängt die Zeit je Projekt an der Reihenfolge):

| Ablauf | Projekt | vorher | nachher | voller Lauf nachher |
| --- | --- | --- | --- | --- |
| wer-darf-was | desktop-hell | 2,1 s | 4,9 s | 1,8 s |
| wer-darf-was | desktop-dunkel | 2,1 s | 5,0 s | 1,9 s |
| wer-darf-was | mobile-hell | 2,0 s | 4,7 s | 1,8 s |
| wer-darf-was | mobile-dunkel | 2,0 s | 4,0 s | 1,7 s |
| abkuerzungen | desktop-hell | 42,6 s | 108 s | 84 s |
| abkuerzungen | desktop-dunkel | 96 s | 53,9 s | 56,4 s |
| abkuerzungen | mobile-hell | 84 s | 66 s | 46,7 s |
| abkuerzungen | mobile-dunkel | 108 s | 120 s | 84 s |
| abkuerzungen | ganzer Ablauf (letztes Projekt) | 1,9 min (124 s Lauf) | 2,0 min (136 s Lauf) | – |
| voller Lauf `--core` | alle | 658 s (48 Abläufe) | 703 s (51 Abläufe) | – |

Die Zuschläge bleiben unter 60 s je Projekt. desktop-hell bei `abkuerzungen` liegt in diesem Einzellauf 65 s höher, weil es dort als dritter Passkey-Nutzer an die Reihe kam; seine eigene Mehrarbeit ist eine Bestätigung mehr (2 Token im Auth-Bucket, ca. 13 s) plus wenige Sekunden Prüfung. Im vollen Lauf ist es 84 s.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Abberufen nur in desktop-hell, Zeitlimit 180 s:** Mit Abberufen in allen vier Projekten (+4 Passkey-Bestätigungen am gemeinsamen Bucket, 10 je Minute) liefen im Einzellauf drei Projekte in das Zeitlimit von 120 s. Darum prüft nur desktop-hell das Abberufen; da der Fokus dort vom selben `run()` gesetzt wird, ist das ausreichend. Das Ernennen-mit-Fokus läuft in allen vier. `test.setTimeout(180_000)` ist Puffer, weil das letzte Projekt schon vorher bei ~1,8–2,0 min lag (Vorbild: `spenden`, `finanzen` mit 180–300 s).
- `expectWraps` ändert nur den Textknoten (`nodeValue`) und setzt ihn in `finally` zurück, damit React seinen Knoten behält; der Knopf wird über `[data-copy-open]` gefunden, weil sich sein Name während der Prüfung ändert.
- Profilknopf: Name aus `.vh` (clip-path) statt `aria-label`, `title` unverändert; e2e-Abläufe, die ihn per Rolle und Name finden (`anmelden`, `seitenleiste`), sind im vollen Lauf grün.
- Keine `test.fixme`, kein Eintrag für `factory/backlog.md` nötig: kein großer Fund. Kleiner offener Punkt ohne Fixme: `elmPartiallyObscuring` (77 Hinweise) bleibt Hinweis, siehe Doku.
- Keine Kern-/Modul-Änderung, keine neue Abhängigkeit, kein PDF auf Platte (nur Buffer im Speicher), axe-Gründe enthalten nur messageKey/Check-ID und Selektoren.

Status: FERTIG
