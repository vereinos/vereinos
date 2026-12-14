# Browserprüfung für das Chat-Modul

## Ziel
`./scripts/browsercheck` prüft heute nur die Imkerei. Die Oberfläche des Chats (`web/chat`) klickt deshalb niemand automatisch durch: CSP, Konsole, axe, 360 px und Dunkelmodus prüft bisher nur ein Mensch von Hand. Danach startet `./scripts/browsercheck --module chat` das echte Chat-Image hinter dem Testkern und lässt einen Grundablauf in allen vier Projekten laufen. Builder und Approver können das selbst aufrufen.

## Umfang
- **`scripts/browsercheck`**: `--module chat` wird angenommen (`case $module` → `chat) rights="" ;;`). Ohne `--module` bleibt `imkerei` der Standard. Der Hilfetext nennt `imkerei` und `chat`. Speicher und CPU kommen wie bisher aus `module.json` (Chat: 96 MB, 0,5). Die Variablen `IMKEREI_*` bleiben gesetzt, der Chat liest sie nicht. `route_module` (nur `--core`) bleibt `imkerei`.
- **`core/cmd/vos-testcore`** (klein halten):
  - `-rights` darf leer sein, aber nur wenn das Manifest keine `provides.rights` hat. Der Chat hat keine, denn jedes Konto darf chatten. Hat ein Manifest Rechte, bleibt mindestens eins Pflicht, sonst würde ein Tippfehler bei der Imkerei still durchgehen.
  - Attrappen `POST /api/v1/module/notifications` und `POST /api/v1/module/counters`: Basic-Auth wie beim Mitgliederverzeichnis (Client-ID = Modul, Secret aus der Datei, sonst `401`). Den Body höchstens 64 KiB lesen und verwerfen, dann `202`. Nichts wird gespeichert oder geloggt. Ohne die Attrappen bekäme der Chat bei jeder Nachricht eine `404` und schriebe Warnungen in `module.log`.
  - Mitgliederverzeichnis und Testperson bleiben, wie sie sind: Anna Imkerin meldet sich an, Bernd Bienenfreund und Clara Wabenfee sind die Partner für ein Direktgespräch. Neue Personen kommen nicht dazu.
  - Tabellengetriebene Tests in `testcore_test.go`: leere Rechte mit und ohne `provides.rights`, beide Attrappen mit richtigem Secret, falschem Secret und ohne Secret.
- **`web/e2e/Dockerfile`** (und `Dockerfile.dockerignore`, falls nötig): `COPY web/chat/src/locales ./chat/src/locales`.
- **`web/e2e/flows/chat/steps.ts`**: `t = texts('chat')`, `bar = texts('topbar')`, `signIn(page, vos)`, Hilfen für die beiden Menüs ⋮.
- **`web/e2e/flows/chat/grundablauf.spec.ts`**, Ablauf `chat/grundablauf`:
  1. `/login` → Gesprächsliste mit oberer Leiste, `vos.check`.
  2. „Neues Gespräch“ → `/neu`: Suche „bernd“ (klein geschrieben) findet Bernd Bienenfreund, die eigene Person steht nicht in der Liste, `check` → Klick öffnet `/c/:id` mit Bernd im Kopf.
  3. Nachricht `Hallo <ablauf> <projekt>` eingeben, über den Knopf „Senden“ schicken (in allen Projekten gleich) → erscheint als eigene Nachricht, `check` → neu laden, die Nachricht steht noch da.
  4. Menü ⋮ „Optionen zum Gespräch“ nur per Tastatur: Fokus auf den Knopf, Enter öffnet, Fokus liegt auf dem ersten Eintrag, ArrowDown/ArrowUp/Home/End bewegen ihn, `check` bei offenem Menü, Escape schließt und gibt den Fokus an den Knopf zurück. Kein Eintrag wird ausgelöst, Stummschalten also nicht (siehe unten).
  5. Mobil: „Zurück“ zur Liste. Desktop: Liste und Verlauf stehen nebeneinander. In beiden Fällen steht das Gespräch mit Bernd in der Liste, `check`.
  6. Menü ⋮ über der Liste per Tastatur öffnen, `check`, „Abmelden“ mit Enter → Text „Abgemeldet aus dem Chat …“ mit „Wieder anmelden“, `check`.
- **Annahmen wegen der gemeinsamen Testperson** (alle vier Projekte sind Anna und laufen parallel): `POST /conversations/direct` ist idempotent (`200`/`201`), alle Projekte landen also im selben Gespräch mit Bernd. Der Ablauf sucht nur seine eigene Nachricht, und Zahlen zu Ungelesenen prüft er nicht. Stummschalten würde zwischen den Projekten hin- und herschalten und bleibt deshalb aus. Abmelden beendet nur die Sitzung des eigenen Browser-Kontexts. Kein `networkidle`, weil der SSE-Stream offen bleibt.
- **`docs/browserpruefung.md`**:
  - Aufruf: Zeile `./scripts/browsercheck --module chat`.
  - Aufbau: Testperson „Chat: keine Rechte“, die Attrappen in der Liste „Nachgebaut sind nur“.
  - Abläufe: Zeile für `chat/grundablauf`.
  - „Was nicht geprüft wird“: „das Chat-Modul“ streichen und durch die Grenzen unter „Später“ ersetzen.
  - Laufzeit des Chat-Laufs nennen.

## Nicht im Umfang
Änderungen am Chat selbst. Eine Ausnahme: Ein Befund, den der Lauf belegt, wird im Job behoben, wenn er klein ist, sonst als Folgejob gemeldet. `allow.ts` bleibt tabu. Ebenfalls nicht dabei: eine zweite angemeldete Testperson, Leiste mit Zähler-Abzeichen, Imkerei und Chat in einem Aufruf, CI.

## Akzeptanzkriterien
1. `./scripts/browsercheck --module chat` endet mit Exit 0. Der Bericht `report.md` zeigt `chat/grundablauf` und `sdk/nav` grün in allen vier Projekten, Selbsttest ok, `csp.module` in `report.json` gesetzt.
2. `./scripts/browsercheck --module chat --flow grundablauf` und `--flow chat/grundablauf` lassen nur diesen Ablauf laufen.
3. `./scripts/browsercheck` (ohne `--module`) prüft weiter die Imkerei, unverändert grün.
4. Gegenprobe (lokal, nicht committen): ein `console.error('browsercheck test')` in `web/chat/src/app.tsx` → Exit 1 mit dem Befund Konsole in allen vier Projekten.
5. `module.log` des grünen Laufs enthält keine Warnung zu Benachrichtigungen oder Zählern (`404`/`401`).
6. Go-Tests des Testkerns: Bei leerem `-rights` startet er mit dem Chat-Manifest, mit dem Imkerei-Manifest scheitert er. Die Attrappen antworten `202` mit richtigem Secret, sonst `401`, und ihre Antwort enthält nichts aus dem Body.
7. `--module chat --break-secret` endet mit Exit 2, oder die Doku sagt ausdrücklich, dass das für den Chat nicht gilt und warum (der Chat ruft das Verzeichnis beim Start nicht ab).
8. Ein warmer Lauf mit `--module chat` braucht höchstens 3 Minuten (Messung steht in der Doku). Danach ist `docker ps --filter name=vos-bc-` leer.
9. `./scripts/check` ist grün, auch `pnpm --filter @vereinos/e2e typecheck` und `unit`.

## Sicherheit & Datenschutz
Alle Testdaten sind erfunden (Namen aus dem Testkern, Nachrichtentext nennt nur Ablauf und Projekt) und liegen auf tmpfs. Die Attrappen speichern und loggen nichts. Benachrichtigungen enthalten ohnehin keinen Nachrichtentext, aber Subjects. Die Attrappen prüfen das Secret, und der Testkern lauscht weiter nur auf 127.0.0.1 im internen Netz. Die Lockerung bei `-rights` gilt nur für Manifeste ohne Rechte. Der Testkern bleibt ein Testwerkzeug, das weder Release noch Paket enthält (bestehender Test in `packaging/`). Das Modul spricht weiter nur über `VOS_CORE_URL`.

## Vorbild
Der eigene Imkerei-Aufbau: `signIn` in `steps.ts`, Texte aus `de.json`, Namen mit Ablauf und Projekt. Die Tastaturprüfung des Menüs folgt dem Muster „Menu Button“ der WAI-ARIA APG, das `web/chat/src/components/menu.tsx` umsetzt.

## Später
- Zweite angemeldete Testperson im Testkern. Damit ließen sich live zugestellte Nachrichten (SSE zwischen zwei Kontexten), Lesezeiger und Ungelesen-Zähler prüfen, ebenso Stummschalten ohne Wettlauf zwischen den Projekten.
- Dateien und Bilder anhängen (Fortschritt, Vorschaubild, EXIF-Hinweis), Gruppen, Bearbeiten und Löschen.
- Abzeichen „Chat“ in der oberen Leiste: Der Testkern müsste den gemeldeten Zähler an `/api/v1/topbar` weitergeben.
- Stille Erneuerung nach Ablauf der Sitzung (`/login?silent=1`).
- Imkerei und Chat in einem Aufruf (`--module all`), CI auf Codeberg.
