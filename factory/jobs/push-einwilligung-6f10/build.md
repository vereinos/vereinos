## Runde 1
Status: FERTIG
Commits: 0dd9194 Store push consent version per device, ask again if outdated
Geändert:
- `core/internal/store/migrations/0031_push_consent.sql`: `consent_version` (DEFAULT 0, CHECK ≥ 0) und `consent_at` (NOT NULL, GLOB) per `ADD COLUMN`, danach `consent_at = created_at`. Kein Neuaufbau der Tabelle, Begründung unten.
- `core/internal/store/migrate_test.go`: `TestMigration0031PushConsent`. Datenbank auf 0030 mit zwei Geräten und einem wartenden Push: danach Fassung 0, `consent_at = created_at`, Warteschlange bleibt, CHECKs greifen (AK 1).
- `core/internal/push/push.go`: Konstante `ConsentVersion = 1`, der Kommentar nennt die abgedeckten i18n-Schlüssel und das Gegenstück in der App.
- `core/internal/push/subscriptions.go`: `Subscription.ConsentVersion`, `ErrConsentOutdated`. `Subscribe` verlangt die aktuelle Fassung (`fields.consentVersion = "outdated"`) und setzt Fassung und `consent_at = now` bei Neuanlage, Kontowechsel und erneutem POST. `refresh` (Confirm/Renew) lässt die Einwilligung unverändert. Confirm bricht bei veralteter Fassung vor jeder Änderung ab. `Devices` liefert `ConsentAt`/`ConsentCurrent`.
- `core/internal/push/http.go`: `consentVersion` im Körper, 409 `consent_outdated`, `consentAt`/`consentCurrent` in `GET devices`.
- `core/internal/push/sender.go`: `Enqueue` nur für `consent_version = ConsentVersion`. `process` verwirft wartende Einträge veralteter Geräte ohne Anfrage („skipped“).
- `core/internal/push/export.go`: `consent_version`, `consent_at` in `core/push.json`.
- `core/internal/push/*_test.go`: `TestSubscribeConsent` (tabellengetrieben: fehlt/0/älter/neuer → 400, 1 → Fassung und Testuhr, erneuter POST und Kontowechsel erneuern), `TestConfirmConsentOutdated` (409, `last_seen_at` und Endpunkt unverändert, danach 204), `TestRenewKeepsConsent` (AK 5, für Fassung 0 und 1), `TestOutdatedConsentGetsNoPush` (AK 4, auch das Verwerfen beim Versand), dazu die Erweiterung von `TestDevicesAPI` und `TestExportOf` (AK 6).
- `core/internal/records/records.go` und `records_test.go`: Die Datenart „Gerät“ nennt Fassung und Zeitpunkt der Einwilligung (Art. 7 Abs. 1). Ein Test prüft beide Sprachen (AK 9).
- `web/app/src/lib/push.ts`: `PUSH_CONSENT_VERSION`, `report` sendet `consentVersion`, `syncPush` gibt bei 409 `'consent'` zurück und lässt Abo und ID stehen, `declineConsent()`, `Device.consentCurrent`.
- `web/app/src/components/push.tsx`: `usePushSync` liefert `{open, close}`. `PushConsentDialog` hat jetzt `variant: 'new' | 'renew'` mit `renewIntro`, der Einwilligungssatz `dialog.consent` mit `{{button}}` gehört zum `aria-describedby`-Absatz, und „Jetzt nicht“ ruft bei `renew` `declineConsent()` auf. `PushDevices` zeigt „Zustimmung nötig“ und beim eigenen Gerät „Zustimmen“.
- `web/app/src/components/app-shell.tsx`: rendert den `renew`-Dialog aus `usePushSync`.
- `web/app/src/locales/{de,en}.json`: `dialog.service` überarbeitet; neu sind `dialog.consent`, `dialog.renewIntro`, `push.consentNeeded` und `push.consentAgain`. `dialog.browser` hat jetzt `{{button}}`.
- `web/app/src/pages/push.test.tsx`: neuer Block „consent again after a new dialog“ (AK 7: 409 → Dialog mit `renewIntro`, „Erlauben“ → POST mit `consentVersion: 1`, „Jetzt nicht“ → DELETE und Kündigung des Abos, Schließen ruft keine API auf). Liste mit „Zustimmung nötig“/„Zustimmen“. AK 8: Einwilligungssatz nach `denied` und nach `error` mit „Noch einmal versuchen“. Den Test zum Hinweistext habe ich an den neuen Text angepasst.
- `web/e2e/flows/core/mitteilungen.spec.ts`: neuer Browserprüfungs-Ablauf, der beide Dialogvarianten bei 360 px und Desktop öffnet (AK 10).
- `docs/datenschutz/push.md`, `docs/benachrichtigungen.md`: Datenart, Fassung/Nachweis, Versandsperre, erneute Zustimmung, neuer Dialoginhalt und API. `docs/browserpruefung.md`: Ablauf `core/mitteilungen`, Zahl der Abläufe korrigiert (stand schon vorher falsch auf „sechs“).

Prüfungen: `./scripts/check` grün. `./scripts/browsercheck --core` grün, 32/32 (8 Abläufe × 4 Darstellungen), ohne axe-Befund. Als Hinweise bleiben „axe ungeprüft“ (Kontrast hinter dem Backdrop) und die Sprungmarke < 48 px, wie bei den anderen Abläufen.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Migration ohne Neuaufbau:** `consent_at` bekommt `DEFAULT '1970-01-01T00:00:00Z'`. SQLite verlangt für `ADD COLUMN … NOT NULL` einen Default und prüft den CHECK gegen bestehende Zeilen. Ein `''` würde am GLOB scheitern. Ein Neuaufbau der Tabelle hätte das `DROP` per CASCADE auf `push_queue` durchgereicht, weil `foreign_keys` in der Migrations-Transaktion an ist, und wartende Pushes gelöscht. Der Default ist unschädlich: Der Kern setzt die Spalte immer, und eine Zeile mit Default hätte Fassung 0, bekäme also nichts.
- **Kern akzeptiert nur `==` ConsentVersion**, auch keine höhere Fassung (Spec: Ein veraltetes Bundle kann nichts bestätigen, ein fremdes auch keine erfundene Fassung).
- **Confirm-Reihenfolge:** Erst Validierung (400), dann Gerät des Kontos (404), dann Fassung (409). Bei 409 geschieht nichts, auch nicht das Zusammenführen doppelter Endpunkte.
- **Renew bei Duplikat:** Fällt bei `refresh` ein zweites Gerät mit demselben Endpunkt weg, behält das verbleibende seine eigene Fassung (unverändert, wie in der Spec). Ein Sonderfall: Hätte das gelöschte Duplikat Fassung 1 und das bleibende 0, fragt die App neu. Das ist bewusst nicht zusammengeführt.
- **Abweichung von der Spec:** Bei erteilter Browser-Erlaubnis blendet der Dialog den Satz `dialog.browser` („Nach „Erlauben“ fragt dein Browser …“) aus, weil der Browser dann nicht fragt und der Satz falsch wäre. In den übrigen Fällen steht er mit `{{button}}` da.
- **„Jetzt nicht“ (renew)** nutzt `forgetThisDevice` (DELETE mit 5 s Zeitlimit, Fehler werden ignoriert, danach ID vergessen und Abo im Browser kündigen). Scheitert das DELETE, bleibt das Gerät mit Fassung 0 beim Kern, bekommt nichts und fällt nach 180 Tagen weg. In der Geräteliste entfernt die App das eigene Gerät sofort und meldet „… bekommt keine Mitteilungen mehr.“
- **Nach „Erlauben“ im Start-Dialog** gibt es keine eigene Statusmeldung, weil die App-Shell keine Liveregion hat: Der Dialog schließt sich nur. In den Einstellungen meldet `PushDevices` wie bisher „Mitteilungen sind … eingeschaltet“.
- **E2E-Ablauf:** Die Headless-Shell des Runners verweigert Benachrichtigungen immer, auch mit `grantPermissions`. Der Ablauf setzt deshalb per `addInitScript` `Notification.permission` auf „default“ und liefert für den `renew`-Fall die Geräteliste per `page.route` aus. „Erlauben“ klickt er nicht, es entsteht kein Abo und es werden keine Daten geändert.
- `sw.js` sendet bei `pushsubscriptionchange` weiterhin kein `consentVersion` und muss es auch nicht (Renew).

## Runde 2
Status: FERTIG
Commits: aef78c7 Confirm push renewal choice, keep outdated devices unseen
Geändert:
- `web/app/src/components/push.tsx`: neue Komponente `PushRenew` (Start-Dialog aus `usePushSync` plus Snackbar mit `aria-live="polite"`, M3-Tokens `inverse-surface`/`inverse-primary`, über der Navigationsleiste, bleibt bis „Schließen“). Nach „Jetzt nicht“ meldet sie `push.declined`, nach „Erlauben“ `push.enabled`. `PushConsentDialog` hat für `renew` den eigenen Titel `dialog.renewTitle`. In `PushDevices` steht bei fremden Geräten hinter „Zustimmung nötig“ der Zusatz `push.consentElsewhere`.
- `web/app/src/components/app-shell.tsx`: rendert nur noch `<PushRenew />`.
- `web/app/src/locales/{de,en}.json`: `push.declined`, `push.consentElsewhere`, `dialog.renewTitle`.
- `web/app/src/pages/push.test.tsx`: Snackbar nach „Jetzt nicht“ (und Schließen), nach „Erlauben“, keine Snackbar nach Escape, Titel „Weiterhin Mitteilungen bekommen?“, Zusatz nur beim fremden Gerät.
- `core/internal/push/subscriptions.go`: `refresh` setzt `last_seen_at = CASE WHEN consent_version >= ? THEN ? ELSE last_seen_at END`. Ein Renew bei veralteter Fassung schreibt den Zeitpunkt also nicht fort, die 180-Tage-Bereinigung greift weiter. Confirm bricht davor schon mit 409 ab. In der `Devices`-Abfrage heißt der Ausdruck jetzt `AS consent_current`.
- `core/internal/push/subscriptions_test.go`: `TestRenewKeepsConsent` prüft `last_seen_at`: Bei Fassung 0 bleibt der alte Zeitpunkt, bei Fassung 1 kommt der neue.
- `core/internal/push/sender.go`: Kommentar zu `SendDue` umgebrochen.
- `web/e2e/flows/core/mitteilungen.spec.ts`: Der Renew-Dialog wird über `renewTitle` gefunden. Neu ist eine Probe bei 360×640: Der Dialog liegt ganz im Viewport, „Jetzt nicht“ und „Erlauben“ lassen sich in den Sichtbereich scrollen und sind nicht verdeckt (`elementFromPoint`). Außerdem prüft die Probe, dass beim eigenen Gerät kein Zusatz `consentElsewhere` steht.
- `docs/datenschutz/push.md`, `docs/benachrichtigungen.md`: Titel, Snackbar, Zusatz bei fremden Geräten, `last_seen_at` bei Renew mit veralteter Fassung.

Prüfungen: `./scripts/check` grün (Protokoll `.cache/check-r2.log`). `./scripts/browsercheck --core` grün, 32/32, Exit 0 (`.cache/browsercheck/20261109T074725Z`). Als Hinweise bleiben wie bisher „axe ungeprüft“ und die Sprungmarke < 48 px.

Review-Punkte:
- review-ux-1 [mittel] Rückmeldung nach „Jetzt nicht“: behoben (Snackbar mit Liveregion, de+en, Test). Nach „Erlauben“ zeigt die Snackbar jetzt ebenfalls eine Bestätigung, damit fällt der Hinweis aus Runde 1 weg, die App-Shell habe keine Liveregion.
- review-ux-1 [niedrig] Titel für `renew`: behoben („Weiterhin Mitteilungen bekommen?“ / „Keep getting alerts?“).
- review-ux-1 [niedrig] fremde Geräte: behoben („Zustimmung nötig – Zustimmen geht nur auf dem Gerät selbst.“).
- review-security-1 [niedrig] `last_seen_at` bei Renew: behoben, mit Testfall.
- review-code-1 [niedrig] Kommentar in sender.go und Spaltenalias: behoben.
- review-ui-1 [niedrig] renew-Dialog bei 360×640: geprüft per Playwright-Probe im Ablauf `core/mitteilungen`, in allen vier Darstellungen grün. Der native `<dialog>` liegt im Top-Layer, die Navigationsleiste kann ihn nicht verdecken. Die Überlappung im Screenshot aus Runde 1 kam vom Vollseiten-Screenshot. Eine Änderung am Dialog war nicht nötig.

Hinweise für Reviewer:
- Die Snackbar verschwindet nicht von selbst (kein Zeitlimit, WCAG 2.2.1), sondern erst mit „Schließen“ oder beim Neuladen. Der Container mit der Liveregion ist immer im DOM und leer ausgeblendet (`empty:hidden`), damit Screenreader die Meldung ansagen. Den Fokus verschiebt sie nicht.
- Die Snackbar selbst zeigt der Browserprüfungs-Ablauf nicht: Der Start-Dialog braucht ein echtes Push-Abo, und das hat die Headless-Shell nicht (siehe Runde 1). Abgedeckt ist sie per vitest.
