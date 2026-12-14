## Runde 1
Status: FERTIG
Commits: 9ecea7bf browsercheck: report a network idle wait that ran out as a hint · ada8aa3d browsercheck: read every fetch body in flows, add pageFetch helper · 41408c95 docs: browsercheck run times before and after reading fetch bodies
Geändert:
- `web/e2e/src/check.ts` – `Vos` merkt sich offene Anfragen (`request`/`requestfinished`/`requestfailed`); `settle()` legt bei `errors.TimeoutError` von `waitForLoadState('networkidle')` einen Hinweis `idle` an (page, step, screenshot, Detail „Netzwerk nach N s nicht ruhig; offen: <bis zu 3 verschiedene Methode+Pfad>“, Pfade durch `clean`, je 120 Zeichen); andere Fehler bleiben still.
- `web/e2e/src/findings.ts` – `Kind` um `idle` ergänzt, Doku von `hints`.
- `web/e2e/src/report.ts` – `networkidle N` in „Hinweise, kein Fehler“ (gezählt je Lauf, nicht dedupliziert, weil jeder Treffer die volle Zeit kostet), darunter Zeile „networkidle nicht erreicht: Ablauf · Projekt · Schritt; …“ mit höchstens 3 Fundstellen und „… und N weitere“; `KIND_TEXT.idle`.
- `web/e2e/src/report.test.ts` – zwei Tests: idle-Hinweis mit Ablauf/Projekt/Schritt, Lauf bleibt grün, Exit 0, kein Abschnitt Befunde; vier Hinweise → Zahl 4, drei Fundstellen + „… und 1 weitere“.
- `web/e2e/src/fetch.ts` (neu) – `pageFetch(page, method, url, body?)`: `page.evaluate`, `credentials: 'same-origin'`, `cache: 'no-store'` (für karte, das vorher `no-store` nutzte), Body immer ganz gelesen, `{ status, ok, headers, text }`, Header-Namen klein.
- Fundstellen (siehe Tabelle unten), `web/e2e/src/core.ts` (`reauth`, `acceptInvite`).
- `docs/browserpruefung.md` – Bullet `networkidle` unter „Was geprüft wird“, Absatz „API-Aufrufe aus der Seite“ (5 Sätze: Falle, Helfer, mehrstufige Abläufe, Hinweis, Verhalten von `waitForLoadState`) unter „Neuen Ablauf anlegen“, Absatz „Laufzeit vorher/nachher“ mit Datum, `report.md`-Beschreibung ergänzt.
Prüfungen: ./scripts/check – grün („✓ all checks passed“, „# skipped 0“, „# fail 0“; vorher war im WT `cd web && pnpm install` nötig, `web/ui` hatte kein `tsc`). `./scripts/browsercheck` für imkerei, spenden, chat, beitraege, finanzen, `--core` auf ada8aa3d: alle Exit 0 (Tabelle unten).

### Messung (je ein Lauf, `--out .cache/browsercheck/<label>-<ziel>` im WT)
Last = loadavg 1 min am Start → Ende. Andere Fabrik-Jobs liefen zeitgleich; Werte über 12 sind angegeben, nicht abgewartet (die Last schwankte zwischen 5 und 68 binnen Minuten).

| Lauf | vorher (9ecea7bf, nur Hinweis) | idle vorher | nachher (ada8aa3d) | idle nachher |
| --- | --- | --- | --- | --- |
| imkerei (kalt) | 495 s, Exit 0, Last 27 → 12 | 0 | 367 s, Exit 0, Last 26 → 7 | 0 |
| imkerei (warm) | 489 s, Exit 0, Last 6 → 20 ¹ | 0 | 372 s, Exit 0, Last 9 → 11 | 0 |
| spenden (kalt) | 188 s, Exit 0, Last 12 → 9 | 4 | 66 s, Exit 0, Last 7 → 7 | 0 |
| spenden (warm) | 192 s, Exit 0, Last 23 → 7 | 4 | 86 s, Exit 0, Last 11 → 20 | 0 |
| chat | 42 s, Exit 0, Last 9 → 12 | 0 | 35 s, Exit 0, Last 7 → 6 | 0 |
| beitraege | 329 s, Exit 0, Last 12 → 30 | 1 | 65 s, Exit 0, Last 6 → 5 | 0 |
| finanzen (mit Vorjahr) | 260 s, Exit 0, Last 30 → 30 | 0 | 263 s, Exit 0, Last 5 → 68 | 0 |
| --core | 417 s, Exit 0, Last 30 → 39 | 0 | 344 s, Exit 0, Last 68 → 9 | 0 |

¹ Der erste warme imkerei-Lauf (Last 39 → 23, Spitze über 40) lief ins globale Zeitlimit von 600 s (Exit 2, 121/121 gelaufenen Abläufe grün, 0 idle); wiederholt bei Last 6 mit 489 s.

Die Hinweise vorher:
- spenden: `spenden/jahreslauf` in allen vier Projekten, Schritt „Jahreslauf, Vorschau“, `/run?year=…`, „Netzwerk nach 20 s nicht ruhig; offen: POST /api/donations, …“ – das `fetch` in `jahreslauf.spec.ts:111` (vereinfachter Nachweis) las seine Antwort nicht, direkt danach `page.goto`.
- beitraege: `beitraege/einzug` · mobile-hell · „Einzug, Wiederherstellung“, `/collections`, offen `PUT /api/settings, PUT /api/settings/creditor` (`ensureDebitSetup`).

Der Gewinn in beitraege (329 → 65 s) ist größer als 20 s je Hinweis: Derselbe Hinweis steht je Test nur einmal (Deduplizierung nach Art und Text in `Vos.add`), die Wartezeit fällt aber bei jedem folgenden `vos.check` der Seite erneut an. imkerei hatte vorher keinen Hinweis; der Unterschied 489 → 372 s ist sehr wahrscheinlich Last, nicht die Korrektur. Nachher sind imkerei und spenden grün und nicht langsamer.

### Gegenprobe (Akzeptanz 2), danach zurückgenommen
1. Wie in der Spec: In `imkerei/lager.spec.ts` das `pageFetch` durch ein `fetch` ohne Lesen des Bodys ersetzt, `--module imkerei` (377 s, Exit 0): **kein** `idle`-Hinweis. Grund ist genau das in der Spec beschriebene Verhalten: Die Seite war vor dem Aufruf schon einmal `networkidle` (nur SPA-Navigation seit dem Laden), also kehrt `waitForLoadState` sofort zurück; die Anfrage hängt trotzdem.
2. Zusätzlich `await page.reload()` direkt vor dem ungelesenen `fetch` (`--module imkerei --flow imkerei/lager`, Ordner `.cache/browsercheck/gegenprobe2`): `networkidle 4`, in allen vier Projekten Schritt „Beleg am Erwerb“, Seite `/inventory`, Detail „Netzwerk nach 20 s nicht ruhig; offen: GET /api/inventory/movements/<id>/attachments/<id>“. report.md: „networkidle nicht erreicht: imkerei/lager · desktop-dunkel · Beleg am Erwerb; imkerei/lager · desktop-hell · Beleg am Erwerb; imkerei/lager · mobile-dunkel · Beleg am Erwerb, … und 1 weitere.“ (Der Lauf ist rot, weil das Neuladen das Verlaufsfenster schließt, das der Ablauf danach erwartet – nicht wegen des Hinweises.)
3. Gegenstück: dasselbe Neuladen, aber mit `pageFetch` (`gegenprobe3`): kein `idle`-Hinweis (rot aus demselben Grund wie 2).
Danach ist `lager.spec.ts` wieder auf `pageFetch` ohne Neuladen (Stand von ada8aa3d).

### Fundstellen (`grep -rn "fetch(" web/e2e`, ohne `route.fetch()`)
| Stelle | Behebung |
| --- | --- |
| `imkerei/bestandsbuch.spec.ts:35`, `wanderung.spec.ts:84`, `honig.spec.ts:148` | `pageFetch` GET, Prüfung `status` 200 und `headers['content-type']` enthält `text/csv` |
| `imkerei/lager.spec.ts:138` | `pageFetch` GET, `content-disposition` `^attachment;`, `content-security-policy` unverändert |
| `imkerei/karte.spec.ts:156` | `pageFetch` GET `/apiaries` (mit `no-store` wie vorher), CSP-Header |
| `imkerei/varroa.spec.ts:40` | `pageFetch` POST, Status 201 |
| `imkerei/lageplan.spec.ts:36` | `pageFetch` PATCH, Status 200 |
| `imkerei/loeschen-offline.spec.ts:149` | `pageFetch` PATCH, Status 200 |
| `core/gaeste-modul.spec.ts:80` | `pageFetch` POST `/api/v1/auth/guest-link/accept` (ohne den `Accept`-Header von vorher; der Auth-Endpunkt wertet ihn nicht aus) |
| `imkerei/verlauf.spec.ts:21` | `await r.text()` in der Schleife, Kommentar |
| `spenden/steps.ts` 128, 144, 150 (`ensureReceiptSetup`) | `await r.text()` vor `if (!r.ok)`, Kommentar am Anfang des `evaluate` |
| `spenden/steps.ts` 173 (Fehlerweg), 177 (`giveAs`) | `await d.text()` im Fehlerweg, `await r.text()` je Spende |
| `spenden/jahreslauf.spec.ts` 28 (Fehlerweg), 32, 111 | wie oben; 111 hatte gar keine Variable, jetzt `const r` + `await r.text()` |
| `spenden/mine.spec.ts:56` | `await r.text()` vor dem Lesen von `X-Receipt-Number` |
| `spenden/sachspende.spec.ts:25` | Fehlerweg liest `await r.text()` |
| `beitraege/steps.ts` 167, 175 | `await r.text()` vor `if (!r.ok)` |
| `src/core.ts` `reauth` (`/reauth/finish`), `acceptInvite` (Fehlerweg `/invite/begin`, `/invite/finish`) | Antwort in Variable, `await ….text()` |
| `imkerei/verkauf.spec.ts:171`, `finanzen*/…`, alle `(await (await fetch(…)).json())` | lesen schon (json); unverändert |
| `src/core.ts` `request` | liest schon `text()`; unverändert |
Keine weitere Stelle gefunden. Die Bodys im Fehlerweg werden nur gelesen und verworfen, nicht in Fehlermeldungen übernommen.

Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Der Hinweis zählt in `report.md` je Lauf (Ablauf × Projekt × Hinweis), nicht per `sameKey` wie die axe-Hinweise: vier Projekte mit demselben hängenden Aufruf sind vier Wartezeiten.
- Innerhalb eines Tests dedupliziert `Vos.add` gleiche Details; ein Folgeschritt mit derselben offenen Anfrage erzeugt also keinen zweiten Hinweis (Spec „Später“ betrifft das Überspringen der Wartezeit).
- `N s` ist gemessen (gerundet), nicht aus der Konfiguration gelesen; bei 20 s `navigationTimeout` ergibt das 20.
- Offene Anfragen werden über alle Anfragen der überwachten Seite geführt (nicht Fenster aus `watchWindow`); eine Anfrage, für die nie `requestfinished`/`requestfailed` kommt, bliebe im Set – nur Speicher, und im Detail stünde sie dann ggf. mit.
- Chat: vorher und nachher 0 Hinweise, obwohl der Ereignis-Stream offen bleibt (`chat/grundablauf` nutzt deshalb selbst kein `networkidle`). Vermutlich war jedes Dokument vor dem Öffnen des Streams schon einmal 500 ms ruhig, sodass `waitForLoadState` sofort zurückkehrt; nicht weiter untersucht. Da kein Lauf nachher einen Hinweis hat, ist kein Folgejob im Backlog nötig; die Spec-Idee „Später: idle wird Befund“ müsste den Chat dann gesondert prüfen.
