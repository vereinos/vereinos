# Code-Review Runde 2
Prüfungen: ./scripts/check – nicht ausgeführt (laut Auftrag); build.md berichtet grün (Protokoll `.cache/check-r2.log`), inkl. `./scripts/browsercheck --core` 32/32 ohne axe-Befund.

## Befunde
Keine.

Geprüft gegen die drei Review-Punkte aus Runde 1, die laut `build.md` „## Runde 2“ diesen Commit betreffen:
- review-code-1 [niedrig] Kommentarzeile `sender.go:134f` ist jetzt umgebrochen; `subscriptions.go` (`Devices`) hat den expliziten Spaltenalias `AS consent_current` – beide behoben, rein kosmetisch, kein funktionaler Unterschied.
- review-security-1 [niedrig] `last_seen_at` bei `Renew`/`refresh`: Die Aktualisierung ist jetzt bedingt (`CASE WHEN consent_version >= ? THEN ? ELSE last_seen_at END`, parametrisiert mit `ConsentVersion`/`ts`), sodass ein Gerät mit veralteter Fassung bei einem vom Browser ausgelösten Renew nicht mehr als „gesehen“ gilt und die 180-Tage-Bereinigung weiter greift. `TestRenewKeepsConsent` ist entsprechend erweitert (Fassung 0: `last_seen_at` bleibt der ursprüngliche Zeitstempel vor dem Renew; Fassung = `ConsentVersion`: wird auf die aktuelle Testuhr gesetzt) und deckt den Fall ab.
- review-ux-1 [mittel]/[niedrig] (Snackbar, eigener Titel, Hinweis bei fremden Geräten) betreffen nur die Oberfläche; siehe unten.

Zusätzlich zur reinen Code-Sicht (unabhängig von ux/ui, die die UX-/UI-Aspekte vertiefen):
- `PushRenew` kapselt `usePushSync` + `PushConsentDialog` + Snackbar an einer Stelle; `app-shell.tsx` ist dadurch einfacher (kein lokaler `pushConsent`-State mehr), kein unnötiger Re-Export. Kein toter Code.
- Die Snackbar-Logik ist zustandslos bzgl. Netzwerk/Timern: kein Polling, kein `setTimeout`-Ausblenden (bewusst, WCAG 2.2.1, im build.md begründet), schließt nur per Klick. `empty:hidden` verhindert eine leere Liveregion im DOM, passt zum bestehenden Muster in `PushHint`.
- `onClose(notNow?: boolean)` wird konsistent verdrahtet: `notNow()` ruft `onClose(true)`, der native Schließen-/Esc-Pfad in `dialog.tsx` ruft weiterhin `onClose()` ohne Argument → kein API-Aufruf beim bloßen Schließen, wie in AK 7 gefordert und durch den Test „closing changes nothing and calls no API“ (jetzt zusätzlich mit Snackbar-Leerprüfung) abgedeckt.
- `consentElsewhere` erscheint nur bei `d.id !== mine`, getestet in `push.test.tsx` (`items[0]` ohne, `items[1]` mit Zusatz) und im E2E-Ablauf (`consentElsewhere` beim eigenen Gerät explizit negativ geprüft).
- Die neue 360×640-Probe im Browserprüfungs-Ablauf (`mitteilungen.spec.ts`) prüft Position/Erreichbarkeit der Knöpfe über `boundingBox`, `scrollIntoViewIfNeeded`, `toBeInViewport` und `elementFromPoint` – deckt den aus review-ui-1 offen gelassenen Verdacht ab, ohne die Dialog-Komponente selbst anfassen zu müssen (begründet: natives `<dialog>` im Top-Layer).
- Keine neuen Abhängigkeiten. Keine Ressourcen- oder Nebenläufigkeitsprobleme erkennbar; die SQL-Änderung bleibt parametrisiert (kein SQL aus Nutzereingaben zusammengesetzt).
- i18n: `declined`, `consentElsewhere`, `dialog.renewTitle` sind in de und en vorhanden, Platzhalter-frei bzw. ohne neue `{{}}`-Variablen über das Bestehende hinaus.

Urteil: OK
