# Sammeljob 10: Assistent, Push-Dialog, Epoch-Test, Abmelde-Hinweis, mobile Aufnahmen

## Ziel
Vier kleine Restpunkte aus früheren Jobs: Wer ohne `members.write` den Vereins-Assistenten fortsetzt, landet nicht mehr auf einem Schritt, den er nicht ausführen darf; der Push-Dialog spricht sauber übersetzbar und endet immer mit einem Hauptknopf. Der Release-Epoch-Test erkennt gefährliche Ausschlüsse und Bau-Eingaben außerhalb von COPY. Gäste werden beim Abmelden auf wartende Offline-Einträge hingewiesen, und die Browserprüfung zeigt mobile Seiten so, wie das Handy sie zeigt.

## Umfang
1. **Vereins-Assistent** (`web/app/src/pages/club-wizard.tsx`): Ist der gespeicherte Schritt `MEMBER_STEP` und fehlt `members.write` (Rechte geladen), geht der Assistent auf `MEMBER_STEP + 1`. Annahme: als Effekt, der auch greift, wenn die Rechte erst nach dem Assistenten-Zustand ankommen; solange die Rechte laden, bleibt es wie heute (Schritt bleibt stehen).
   **Push-Dialog** (`web/app/src/components/push.tsx`, `PushDialog`): keine Verkettung zweier Übersetzungen per Template-String – bei Brave wird `blockedBrave` als eigener Absatz innerhalb der `aria-live`-Region gerendert (oder ein eigener Schlüssel mit vollständigem Satz; Wahl beim Bau, Hauptsache kein zusammengesetzter Satz). Im Zustand `unsupported` ist „Schließen“ der Hauptknopf (`variant="default"`), statt nur eines Ghost-Knopfs.
2. **Epoch-Test** (`packaging/epoch_test.go`, `checkBuildInputs`/`copySources`):
   - Ein `!<glob>` darf keinen Einschluss-Pfad selbst treffen (Glob-Abgleich mit `**`-Semantik wie Git `:(glob)`, kleine eigene Funktion, nur Standardbibliothek), und sein fester Anfang (Segmente vor dem ersten Platzhalter) muss in einem Einschluss liegen. `!*/**`, `!**` und `!modules/chat` werden abgelehnt; `!modules/a/**/*_test.go` bleibt gültig.
   - `ADD` im Dockerfile wird abgelehnt („use COPY“). `RUN` mit `--mount=type=bind` wird abgelehnt; `--mount` ohne `type=` zählt als bind (Docker-Standard). `type=cache`/`secret`/`tmpfs` bleiben erlaubt.
   - Neue Fälle in `TestCheckBuildInputs`; die vorhandenen `modules/*/Dockerfile.inputs` und Dockerfiles bleiben gültig (sonst dort minimal anpassen).
3. **Abmelde-Hinweis** (`web/app/src/pages/guest-sign-out.tsx`): Der Kern kann die Warteschlange nicht sehen – sie liegt in IndexedDB im Origin der Modul-Subdomain (`web/imkerei/src/lib/queue.ts`), der Kern hat keine Schnittstelle dazu. Deshalb ein allgemeiner Hinweis unter dem Text, ohne Modulnamen, etwa: „Einträge, die in einem Modul noch auf diesem Gerät warten (zum Beispiel ohne Netz erfasst), werden erst bei deiner nächsten Anmeldung auf diesem Gerät gesendet. Öffne das Modul vorher mit Netz, damit sie jetzt rausgehen.“ Neuer Schlüssel `guestSignOut.pending` in de + en.
4. **Browserprüfung** (`web/e2e/src/check.ts`, beide `page.screenshot(... fullPage: true)`): In Projekten mit `hasTouch` muss die Aufnahme den Zustand zeigen, den die Prüfung gerade gemessen hat. Annahme: Ursache ist das Größenändern der Ganzseiten-Aufnahme in Chromium, das `pointer: coarse` kurz aufhebt; Lösung beim Bau wählen, bevorzugt Aufnahme per CDP `Page.captureScreenshot` mit `captureBeyondViewport` ohne Metrik-Override, sonst Viewport-Aufnahme für Touch-Projekte. Desktop-Projekte bleiben unverändert.

Keine Migration, keine neue Abhängigkeit.

## Nicht im Umfang
- Alles von vereinsstruktur-2c: Gruppen-/Mitgliederseiten in `web/app`, `modules/members/http.go`, Druck/Export/CLI. In `web/app/src/locales/*.json` nur die Blöcke `guestSignOut` und `notifications.push` anfassen (Konflikte klein halten).
- Hinweis auf der Abmeldung für Mitglieder (Konto-Menü) und auf „Überall abmelden“.
- Änderungen an `scripts/release` (die Pathspec-Erzeugung bleibt).

## Akzeptanzkriterien
1. Vitest: Assistent mit gespeichertem `step: 2` („Du im Verein“, Anzeige „Schritt 3 von 5“) und Rechten ohne `members.write` zeigt den Domain-Schritt („Schritt 4 von 5“); mit `members.write` bleibt er auf „Du im Verein“. Push-Test: bei Brave stehen `blocked` und `blockedBrave` als getrennte Elemente im Dialog (kein Template-String im Code mehr); im Zustand `unsupported` gibt es genau einen Knopf „Schließen“ mit Hauptknopf-Stil.
2. `go test ./packaging/` lehnt ab: `!*/**`, `!**`, `!modules/a` (trifft Einschluss), `ADD x /x`, `RUN --mount=type=bind,source=x,target=/x true`, `RUN --mount=target=/x true`; akzeptiert `RUN --mount=type=cache,target=/root/.cache go build` und die bestehenden gültigen Fälle. `TestDockerfileInputs` bleibt grün.
3. Vitest in `guests.test.tsx`: `/gast/abmelden` zeigt den Hinweis `guestSignOut.pending` (de und en vorhanden, i18n-Test grün).
4. `./scripts/browsercheck` für imkerei: Die mobile Aufnahme einer Seite mit Desktop-Hinweis (`data-desktop-only`) zeigt den gesperrten Zustand (Hinweis sichtbar), die Desktop-Aufnahme die Seite. Der Selbsttest (`selftest.spec.ts`) bleibt grün. Handprüfung in `.cache/browsercheck/` reicht, wenn kein automatischer Vergleich möglich ist.
5. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
Keine neuen Daten, Rechte oder Endpunkte. Der Abmelde-Hinweis liest nichts aus Modul-Origins (Modulgrenze bleibt). Der Epoch-Test macht Release-Images robuster (Reproduzierbarkeit, Lieferkette). Assistent: Der Schritt wird nur übersprungen, die Rechteprüfung im Server bleibt maßgeblich.

## Bedienung
Push-Dialog und Abmelde-Seite: alle Texte über i18n (de + en), Material-3-Tokens, keine festen Farben. Der Abmelde-Hinweis ist ruhiger Text (`text-on-surface-variant`), kein Fehler und kein Dialog.

## Später
- Echte Warnung mit Anzahl auf `/gast/abmelden`: bräuchte einen Weg vom Modul zum Kern (z. B. Topbar meldet „n wartend“ per `postMessage` an die Kern-Seite oder ein `/vos/pending`-Vertrag im SDK). Beides erweitert den Modul-Vertrag und gehört in eine eigene Spec.
- Derselbe Hinweis beim Abmelden von Mitgliedern im Konto-Menü.
