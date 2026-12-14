# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Terminal-Bestätigung (`web/app/src/components/terminal-confirm-dialog.tsx`): 1-s-Sperre (`CONFIRM_HOLD_MS`, `released`/`held` je Inhaltsschlüssel `[id, action, module, all]`) und Aktionsanzeige `data-confirm-action` unverändert; `run(true)` bricht bei `held` weiter ab; `inFlight`-Ref gegen Doppelklick unverändert. Einzige Änderung: bei `410` nur `onClosed('expired')` statt zusätzlichem Problem – keine Wirkung auf Freigabe. Tests zur Sperre (`passHold(CONFIRM_HOLD_MS - 1)` → noch gesperrt) und zur Aktionsanzeige bestehen weiter.
- `admin-terminal.tsx`: Ergebnis verzögert sichtbar (`shown`), nur übersetzte feste Ergebnis-Codes, keine Servertexte; neue Anfrage leert weiterhin.
- Fehlertexte (`admin-modules.tsx` `fail` → `useManageErrorText`): nur übersetzte Codes aus `MANAGE_ERRORS`, sonst `forbidden`/`generic`; keine Server-Rohtexte, keine Personendaten. `ReauthCancelled` → leerer Text → Dialog bleibt offen.
- Doppelklick in `ModuleActions`: `pending` blockiert alle Knöpfe der Zeile (`if (locked || pending) return`); Klicks sind diskrete React-Ereignisse, der Zustand ist vor dem nächsten Klick gerendert. Unit-Test und e2e prüfen, dass ein zweiter Klick nichts sendet. `ModuleActionDialog` behält `inFlight`-Ref. Server-seitige Sperre (busy, Update) und Passkey-Reauth bleiben maßgeblich; keine Änderung an Kern/API.
- Sperrlogik: `startLocked`/`stopLocked` enthalten `pending` nicht mehr, `aria-disabled` und `run` berücksichtigen es aber weiter – keine Lockerung.
- `help.tsx`: `tabIndex=0` an `<pre>` nur für Tastatur-Scrollen; kein neues HTML, keine Injektion, kein Risiko.
- Locales: entfernter Schlüssel `problem.expired` nirgends mehr referenziert (Typ `Problem` ohne `expired`).
- Test-Umbauten: Fake-Timer in `domain-setup.test.tsx` und `map-pick.test.tsx` mit Zwischenprüfung „noch gesperrt“ bzw. Gegenprobe `GAP_MS - 1`; `onTestFinished` setzt echte Timer zurück; `flush()` der Imkerei fällt ohne Fake-`setTimeout` auf das alte Verhalten zurück. Ersetzter Test „busy im Dialog“ ist durch strengere Tests (Fehler an der Karte, Fokus, kein Fehler im Dialog) abgelöst. Lauf: `admin-terminal`, `admin-modules-manage`, `help` – 144/144 grün.
- e2e-Abläufe: nur Testdaten (Modul-IDs, feste Hex-IDs), `expectAnswer` nur für erwartete 409.
- Keine neuen Abhängigkeiten, Endpunkte, Rechte oder Daten; Hilfe ohne Geheimnisse.

Urteil: OK
