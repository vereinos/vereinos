# Sammeljob 3: Installationszeile, stabiler Terminal-Test, SDK-Doku Kalender/Postfach

## Ziel
Drei kleine Folgen aus früheren Jobs. Die Architektur nennt einen Installationsweg (`apt install` aus einem Projekt-Repository), den es nicht gibt. `admin-terminal.test.tsx` schlägt unter Last gelegentlich fehl und macht `./scripts/check` unzuverlässig. `sdk/calendar.md` und `sdk/inbox.md` beschreiben ihre Antworten anders als `counters`, `notifications` und `tiles`. Nach dem Job stimmt die Doku, der Test läuft gleich, egal wie stark die Maschine ausgelastet ist, und alle fünf SDK-Seiten sind gleich aufgebaut.

## Umfang
**Teil 1 – `docs/architektur.md` Zeile 139 (nur diese Zeile):** Ersetzen durch den Ist-Stand, sinngemäß: „Installation: signiertes `.deb` aus dem Codeberg-Release laden, Signatur und Prüfsumme prüfen, `install.sh` starten, danach Einrichtungsassistent im Browser ([Installation](installation.md)); Updates genauso über ein geprüftes `.deb` ([Update](installation.md#update)). Ein eigenes apt-Repository gibt es noch nicht.“ Keine weiteren Änderungen an der Architektur.

**Teil 2 – `web/app/src/pages/admin-terminal.test.tsx` deterministisch:**
- Ursache: `passHold()` wartet echt `CONFIRM_HOLD_MS + 20` ms (1 s) per `setTimeout`; Tests mit mehreren `passHold()` plus `until()`-Polling (bis zu 50× `flush()`) brauchen mehrere Sekunden echte Zeit und laufen unter Last ins Testzeitlimit oder in eine Reihenfolge, in der der Haltetimer der Komponente noch nicht gefeuert hat. Vor der Änderung kurz unter Last reproduzieren (z. B. `pnpm test` parallel zu einer CPU-Last) und die Ursache im Commit nennen.
- Lösung (Annahme): Im `describe('a request of the shell')` Fake-Timer für `setTimeout`/`clearTimeout` (`vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })`, in `afterEach` zurück auf echte). `passHold()` wird zu `act(() => vi.advanceTimersByTimeAsync(CONFIRM_HOLD_MS))`. Weil `flush()` in `web/app/src/test/render.tsx` selbst `setTimeout(0)` nutzt, bekommt `flush()` einen Zweig: bei `vi.isFakeTimers()` `vi.advanceTimersByTimeAsync(0)` statt echtem Warten. Andere Tests bleiben unverändert.
- Keine Prüfung entfällt oder wird gelockert; die Haltezeit selbst wird schärfer geprüft (siehe Kriterium 4). Keine Änderung an `terminal-confirm-dialog.tsx`, außer die Fake-Timer erfordern sie nachweislich.

**Teil 3 – `sdk/calendar.md` und `sdk/inbox.md` wie `counters.md`/`notifications.md`/`tiles.md`:**
- Abschnitt `## Fehler` wird `## Antworten`, Tabelle mit Spalten `Status | Body | Bedeutung`, Status in Backticks, Body als vollständiges JSON (z. B. `{"error":"forbidden","rights":["core.calendar.write"]}`, `{"error":"invalid","fields":{"end":"before_start"}}`).
- Erste Zeile der Erfolgsfall: Kalender `200` `{}` (Anlegen/Ersetzen) und `204` (Absagen); Postfach `202` `{"id":"<uuid>"}`.
- Alle bisherigen Zeilen bleiben inhaltlich erhalten (auch `405`, `409`, `507`, `not_pdf`); der Absatz zu den 50 ms und die Hinweise zu Gründen in `fields` bleiben. Ein Unterabschnitt „Codes in `fields` und was zu tun ist“ wie bei `counters.md` nur, wenn er ohne neue Fakten aus dem Code entsteht; Fakten vorher in `core/internal/calendar` bzw. `core/internal/inbox` gegenprüfen.
- Keine Anker auf `#fehler` gefunden; trotzdem nach Umbenennung `grep -rn "calendar.md#fehler\|inbox.md#fehler"` leer.

## Nicht im Umfang
- Übrige Punkte aus „Modulübersicht: Später aus modul-knoepfe-9ef3“ (Rückmeldung im pending-Zustand, Fehlerort Dialog vs. Knopfzeile, Hilfeabschnitt als Liste, aria-live der Terminal-Dialog-Meldungen): Verhaltensänderungen der Oberfläche mit eigenem Browsercheck, kein Kleinkram.
- Übrige Punkte aus „Kern: Später aus fehlendes-recht-da4f“ („Kein Zugriff“ nennt das Recht, `vos-error.v1` für `/vos/*`).
- Ein apt-Repository; weitere Umbauten an `docs/architektur.md`.
- Code- oder API-Änderungen im Kern; keine Migration.

## Akzeptanzkriterien
1. `docs/architektur.md:139` erwähnt kein `apt install vereinos` und kein Projekt-Repository mehr, verlinkt `installation.md` und `installation.md#update`; `git diff docs/architektur.md` zeigt genau eine geänderte Zeile.
2. `admin-terminal.test.tsx` enthält kein echtes Warten auf `CONFIRM_HOLD_MS` mehr (`grep -n "CONFIRM_HOLD_MS + 20"` leer); der Block `a request of the shell` braucht unter 1 s echte Zeit (vitest-Ausgabe).
3. Stabil unter Last: `pnpm test -- admin-terminal` 20× hintereinander grün, während parallel eine CPU-Last läuft (z. B. `yes > /dev/null` je Kern); Ablauf und Ergebnis im Bericht.
4. Neuer bzw. geschärfter Fall im Test „holds Bestätigen…“: nach `CONFIRM_HOLD_MS - 1` ms ist „Bestätigen“ noch `aria-disabled="true"` und ein Klick sendet nichts; nach der vollen Zeit ist es frei. Alle bisherigen `expect`s des Blocks bleiben erhalten.
5. Gegenprobe: Wird `CONFIRM_HOLD_MS` in der Komponente testweise auf 0 gesetzt oder der Haltetimer entfernt, schlägt der Test fehl (im Bericht beschreiben, nicht committen).
6. Die übrigen Tests der Oberfläche laufen unverändert (`pnpm test`, `pnpm typecheck` grün); `flush()` verhält sich ohne Fake-Timer wie bisher.
7. `sdk/calendar.md` und `sdk/inbox.md` haben `## Antworten` mit Tabelle `Status | Body | Bedeutung` inklusive Erfolgszeile; jede bisherige Status/Fehler-Kombination kommt weiterhin vor; Statuscodes und Fehlercodes stimmen mit `core/internal/calendar` und `core/internal/inbox` überein (Stichprobe je Zeile im Bericht).
8. `./scripts/check` grün.

## Sicherheit & Datenschutz
Keine Rechte, Endpunkte oder Daten ändern sich. Die SDK-Beispiele enthalten weiterhin keine Personendaten (nur Pseudonyme, Beispiel-IDs). Die Doku verspricht nichts, was der Kern nicht tut, insbesondere bleibt „Antwort immer gleich, ob Empfänger getroffen wurden“ unverändert stehen.

## Später
- Modulübersicht: Rückmeldung im kurzen pending-Zustand der Knopfzeile; Fehlerort Dialog vs. Knopfzeile vereinheitlichen; aria-live der Terminal-Dialog-Meldungen; Hilfeabschnitt Starten/Anhalten als Liste, falls die Hilfeseiten-Grenze steigt.
- Andere Tests mit echten Wartezeiten > 100 ms nach demselben Muster prüfen.
- Kern: „Kein Zugriff“ nennt das Recht übersetzt; `vos-error.v1` für Modulpfade.
