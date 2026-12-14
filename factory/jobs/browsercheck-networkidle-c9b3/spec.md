# Browsercheck: verschluckten networkidle-Timeout melden, fetch ohne Body beheben

## Ziel
`vos.check` in `web/e2e/src/check.ts` wartet bis zu 20 s auf `networkidle` und verschluckt den Timeout mit `.catch(() => {})`. Ein `fetch` in `page.evaluate`, dessen Body niemand liest, hält in Chromium die Anfrage offen. Dann wartet jeder folgende Schritt die vollen 20 s; in `finanzen/haushalt` wurden aus ~25 s so über 5 min. Danach meldet der Bericht diesen Fall mit Ablauf und Schritt, alle `fetch`-Aufrufe in `web/e2e/` lesen ihren Body, und die Doku nennt die Falle.

## Umfang
- **`src/check.ts`**: Läuft `waitForLoadState('networkidle')` in die Zeitgrenze, wird ein Hinweis (`data.hints`) der neuen Art `idle` angelegt. Er enthält `page`, `step` und `screenshot` wie die anderen Einträge. `detail` lautet „Netzwerk nach N s nicht ruhig; offen: <bis zu 3 Methode+Pfad>“. Dafür merkt sich `Vos` die laufenden Anfragen der Seite über `request`, `requestfinished` und `requestfailed`. Die Pfade laufen durch `clean` (`redact.ts`), wie es die anderen Details tun. Andere Fehler von `waitForLoadState`, zum Beispiel eine geschlossene Seite, bleiben still wie heute. `Kind` in `src/findings.ts` bekommt `idle`.
- **`src/report.ts`**: In `report.md` zeigt die Zeile „Hinweise, kein Fehler:“ zusätzlich `networkidle N`. Darunter steht eine Zeile mit bis zu 3 Fundstellen nach dem Muster „Ablauf · Projekt · Schritt“. Die Tests in `src/report.test.ts` werden ergänzt.
- **Neuer Helfer `src/fetch.ts`**: `pageFetch(page, method, url, body?)` macht den Aufruf mit `page.evaluate` und der Sitzung der Seite. Er liest den Body immer ganz und gibt `{ status, ok, headers, text }` zurück. `headers` sind alle Header als Objekt mit kleingeschriebenen Namen. `request` in `src/core.ts` liest schon heute den Body und bleibt deshalb unverändert.
- **Fundstellen, deren Body nicht gelesen wird** (vollständige Suche nach `fetch(` in `web/e2e/`; `route.fetch()` läuft in Node und ist nicht betroffen):
  - Imkerei, je ein einzelner Aufruf, der auf `pageFetch` umgestellt wird: `bestandsbuch.spec.ts:35`, `wanderung.spec.ts:84`, `honig.spec.ts:148`, `lager.spec.ts:138`, `karte.spec.ts:156`, `varroa.spec.ts:40`, `lageplan.spec.ts:36`, `loeschen-offline.spec.ts:149`.
  - Kern, ebenfalls auf `pageFetch` umgestellt: `core/gaeste-modul.spec.ts:80`.
  - Abläufe mit mehreren Schritten in einem `evaluate`. Hier bleibt die Logik in der Seite und jede Antwort wird mit `await r.text()` gelesen, auch auf dem Fehlerweg vor `return`:
    - `imkerei/verlauf.spec.ts:21`
    - `spenden/steps.ts`: 128, 144, 150, 173 (Fehlerweg) und 177
    - `spenden/jahreslauf.spec.ts`: 28 (Fehlerweg), 32 und 111
    - `spenden/mine.spec.ts:56` (nur Header gelesen)
    - `spenden/sachspende.spec.ts:25` (Fehlerweg)
    - `beitraege/steps.ts`: 167 und 175
    - `src/core.ts`: `reauth` (`/reauth/finish`) und `acceptInvite` (Fehlerweg von `/invite/begin`, `/invite/finish`)
  - Zeilennummern beziehen sich auf den Stand beim Start des Jobs. Taucht beim Bauen eine weitere Stelle auf, kommt sie dazu.
- **`docs/browserpruefung.md`**: 3–5 Sätze unter „Neuen Ablauf anlegen“ zu Falle, Helfer und Hinweis `idle`. Dazu ergänzt der Abschnitt „Was geprüft wird“ die Art `idle`, und bei „Laufzeit“ kommen die Messwerte dazu.
- `scripts/browsercheck` bleibt voraussichtlich unverändert.

## Nicht im Umfang
- Produktcode (Module, Kern, `web/`-Apps außer `web/e2e/`).
- Die Wartezeit nach einem Timeout auf derselben Seite verkürzen, also die 20 s nicht bei jedem weiteren Schritt neu abwarten.
- Den Timeout zu einem Befund machen (siehe Festlegungen).

## Festlegungen (nach Empfehlung)
- **Hinweis, kein Fehler.** Zwei Gründe:
  - Der Chat hält einen Ereignis-Stream offen, laut `flows/chat/grundablauf.spec.ts` gibt es dort deshalb absichtlich kein `networkidle`. Ein Fehler könnte grüne Chat-Läufe ohne echten Mangel rot machen.
  - Wie oft der Timeout heute vorkommt, ist noch nicht gemessen.
  Ein Hinweis macht die Ursache sichtbar, ohne an Exit-Code oder Selbsttest (`SELFTEST_KINDS`) etwas zu ändern.
- **Wie oft der Timeout auftritt, wird zuerst gemessen.** Der Hinweis kommt als Erstes, noch vor den fetch-Korrekturen. Dann folgt je ein Lauf von `--module imkerei`, `spenden`, `chat`, `beitraege`, `finanzen` und `--core`. Im Baubericht stehen für jeden Lauf die Zahl der `idle`-Hinweise und die Dauer. Das ist der Vorher-Stand.
- **Warum das Problem so selten auffällt:** Ein `waitForLoadState` kehrt sofort zurück, wenn das Dokument `networkidle` schon einmal erreicht hat. Der Timeout tritt also nur auf, wenn eine Anfrage hängt, bevor die Seite seit dem letzten Laden ruhig war (in `haushalt` direkt nach `goto`). Das steht auch so in der Doku, sonst sucht man an der falschen Stelle.
- **Ein Helfer nur für einzelne Aufrufe.** Funktionen in `page.evaluate` werden in die Seite übertragen und können dort keine Hilfsfunktionen importieren. Bei Abläufen mit mehreren Schritten bleibt deshalb `await r.text()` an Ort und Stelle, mit dem Kommentar aus `haushalt.spec.ts` als Vorbild.

## Akzeptanzkriterien
1. `./scripts/check` ist grün. `src/report.test.ts` prüft zwei Fälle: Ein `idle`-Hinweis erscheint in `report.md` mit Ablauf, Projekt und Schritt. Er färbt den Lauf nicht rot und ändert den Exit-Code nicht.
2. Gegenprobe, danach wieder zurückgenommen: In `imkerei/lager.spec.ts` wird das Lesen des Bodys entfernt. Der nächste Lauf zeigt mindestens einen `idle`-Hinweis mit `step` des betroffenen Schritts, und das Detail nennt den offenen Pfad. Der Baubericht belegt das.
3. `grep -rn "fetch(" web/e2e` liefert keine Stelle mehr, an der eine Antwort ungelesen bleibt. Ausnahme ist `route.fetch()`. Der Baubericht listet jede Stelle mit der Art, wie sie behoben ist.
4. `src/fetch.ts` mit `pageFetch` gibt es. Alle einzelnen Aufrufe aus dem Umfang nutzen ihn, und kein Ablauf ändert dabei, was er prüft (Status, Header, Inhalt).
5. Die Vorher-Zählung (sechs Läufe, siehe Festlegungen) steht im Baubericht. Dazu kommt die Nachher-Zählung für imkerei und spenden und für jeden Lauf, der vorher `idle`-Hinweise hatte. Ein verbleibender Hinweis ist entweder erklärt (etwa der Ereignis-Stream des Chats) oder als Folgejob im Backlog.
6. Die Laufzeit von `./scripts/browsercheck --module imkerei` und `--module spenden` ist vorher und nachher gemessen, warm und je einmal. Ergebnis und Exit-Code stehen im Baubericht. Nachher sind beide grün und nicht langsamer als vorher.
7. `docs/browserpruefung.md` erklärt die Falle, den Helfer, den Hinweis `idle` und das Verhalten von `waitForLoadState` in höchstens 6 Sätzen. Neben die Laufzeiten kommen die neuen Messwerte mit Datum.

## Sicherheit & Datenschutz
- Nur Testcode mit erfundenen Testdaten.
- Die Pfade offener Anfragen im Hinweis werden wie alle anderen Details mit `clean` (`redact.ts`) geschwärzt und mit `plain` gekürzt. Es werden keine Bodys und keine Header-Werte protokolliert.
- `pageFetch` nutzt nur die Sitzung der Seite mit `credentials: 'same-origin'`. Es greift nicht auf Cookies oder Secrets aus Node zu.

## Später
- Bleibt der `idle`-Hinweis in allen Läufen außer dem Chat bei null, wird er zum Befund. Der Chat bekommt dann eine Ausnahme oder eine eigene Wartebedingung.
- Nach dem ersten Timeout auf einer Seite die weiteren Wartezeiten bis zur nächsten Navigation überspringen.
