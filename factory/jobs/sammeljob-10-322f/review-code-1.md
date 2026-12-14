# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (`# skipped 0`, `✓ all checks passed`)
Zusätzlich gezielt: `npx vitest run club-wizard.test.tsx push.test.tsx guests.test.tsx` – 152/152 grün.

## Befunde
Keine.

Stichpunkte zur Nachvollziehbarkeit (alle in Ordnung befunden):
- Assistent (`web/app/src/pages/club-wizard.tsx:128-131`): Effekt springt nur bei `view === 'ready' && step === MEMBER_STEP && skipMember`; `skipMember` erfordert `grants.state === 'ready'`, also bleibt der Schritt während des Ladens stehen, wie in AC1 gefordert. Testfall für „Rechte kommen erst nach dem Assistenten-Zustand“ (`visibilitychange`) deckt genau die im Umfang genannte Annahme ab.
- Push-Dialog (`web/app/src/components/push.tsx:200-234`): kein Template-String mehr, `blocked` und `blockedBrave` sind getrennte `<p>` in der `aria-live="assertive"`-Region; `unsupported` nutzt jetzt `variant="default"`. Tests prüfen genau das (zwei `<p>`, einziger „Schließen“-Knopf mit `bg-primary`).
- Epoch-Test (`packaging/epoch_test.go`): `globMatch`/`checkExclusion`/`checkRunMounts` nur mit Standardbibliothek; `ADD` und `RUN --mount` ohne `type=`/mit `type=bind` werden abgelehnt, `cache`/`secret`/`tmpfs` bleiben erlaubt; Flags auf Folgezeile werden bewusst abgelehnt (dokumentiert, betrifft keine bestehende Dockerfile). Abweichung „Anfang liegt in einem Einschluss oder darüber“ statt strikt „in einem Einschluss“ ist im Build-Bericht offen begründet (sonst wären bestehende `Dockerfile.inputs` ungültig) und durch `TestGlobMatch`/`TestCheckBuildInputs` mit den in der Spec genannten Fällen (`!*/**`, `!**`, Treffer auf Einschluss) abgedeckt. Bestehende Dockerfiles/`.inputs` bleiben gültig, `TestDockerfileInputs` weiter grün.
- Abmelde-Hinweis (`web/app/src/pages/guest-sign-out.tsx`, `locales/{de,en}.json`): neuer Schlüssel `guestSignOut.pending`, Text ohne Modulnamen, ruhiger Stil (`text-on-surface-variant`), Test prüft den gerenderten Text in de.
- Browserprüfung (`web/e2e/src/check.ts`): `shoot()` nimmt bei `hasTouch`-Projekten nur den Viewport, Desktop bleibt `fullPage: true` (auch im Fehlerfall); Ursache (Chromium hebt `pointer: coarse` während `fullPage`/CDP-Aufnahme kurz auf) im Build-Bericht mit Messung belegt, Rückfall-Lösung entspricht dem in der Spec vorgesehenen Ausweg, falls die bevorzugte CDP-Lösung nicht trägt (sie trägt laut Protokoll nicht). `docs/browserpruefung.md` entsprechend angepasst.
- Nachtrag (Scroll-Padding als Entscheidung des Orchestrators): `web/app/src/index.css` setzt `scroll-padding-top`/`-bottom` auf `html` in `@layer base`, ab `medium` `scroll-padding-bottom: 0` (Seitenleiste statt unterer Navigationsleiste); passt zu Option (c) aus dem Bericht und wurde laut Protokoll per `--core`-Lauf verifiziert (target-size-Befunde verschwunden). Kein Eintrag in `allow.ts`, kein zusätzliches Scrollen in Abläufen nötig.
- Nicht im Umfang respektiert: keine Änderungen an Gruppen-/Mitgliederseiten, nur die Blöcke `guestSignOut`/`notifications.push` in den locales, kein Eingriff in `scripts/release`. Merge-Konflikt in `modules/imkerei/internal/api/guests_test.go` zugunsten von `main` aufgelöst, wie im Bericht beschrieben.
- Konventionen: keine neue Abhängigkeit, Code/Kommentare auf Englisch, Doku-Ergänzung auf Deutsch, i18n-Schlüssel in de+en vorhanden.

Urteil: OK
