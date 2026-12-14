# Security-Review Runde 3
## Befunde
Keine.

## Ohne Befund geprüft
- **Kern unverändert:** `git diff 2dc2a8e..HEAD --stat` zeigt nur 6 Dateien unter `web/app/src/`. Es gibt keine Änderung an `core/`, `go.mod`/`go.sum`, Dockerfiles oder `deploy/`. Die TOTP-Sperre (Reservierung unter `l.mu`, je Konto, für `reauth/totp` und `totp/finish`) ist damit genau der Stand, den ich in Runde 2 mit Angriffstests geprüft habe.
- **Keine neuen Abhängigkeiten:** `web/package.json`, `web/app/package.json` und `web/pnpm-lock.yaml` sind unverändert. `LoaderCircle` stammt aus dem bereits gepinnten `lucide-react` 1.61.0, und `cn` kommt aus dem eigenen Paket `@vereinos/ui` (`web/ui/src/lib/utils.ts`).
- **Live-Regionen:** Die neue `aria-live="polite"`-Region in `reauth-dialog.tsx` und `totp-dialog.tsx` enthält nur den festen Text `auth.security.checking`. Die `assertive`-Region zeigt weiterhin nur übersetzte Fehlertexte aus `errorKind`, die neu ist nur der feste Schlüssel `auth.security.totp.codeLocked`. Der eingegebene Code, das TOTP-Geheimnis und die Antwortdaten des Servers gelangen in keine Live-Region und in keinen Button-Text.
- **Logs/Speicher:** Die geänderten Komponenten enthalten kein `console.*`, kein `localStorage`/`sessionStorage` und kein `dangerouslySetInnerHTML`. Der Code bleibt wie bisher nur im Komponenten-State.
- **Doppelklick-Schutz (`inFlight`-Ref):** Der Schutz wirkt nur in der Oberfläche und ist keine Sicherheitsgrenze. Die maßgebliche Begrenzung bleibt die Sperre auf dem Server. `inFlight` wird im `finally` zurückgesetzt, ein Fehler kann den Dialog also nicht dauerhaft blockieren. Der Abbruch des Passkey-Prompts über `AbortController` beim Schließen ist unverändert.
- **Texte:** Die neutrale Meldung bei `totp_locked` verrät nicht mehr als vorher. Sie sagt nichts darüber, ob der Code richtig war. Die Angabe „15 Minuten“ entspricht der dokumentierten Sperrdauer (`Retry-After: 900`).
- **Tests:** In einer frischen Kopie von HEAD c501c75 im Scratchpad (`sec36r3`, Node 22, `pnpm install --frozen-lockfile`) laufen `tsc --noEmit` fehlerfrei und `vitest run` mit 185/185 Tests grün. Darunter sind die beiden neuen Tests: genau 1 `POST` bei Doppelklick, für die Bestätigung und für die Einrichtung.
- **Alle Punkte aus Runde 1 und 2** sind durch diesen Commit nicht berührt.
Urteil: OK
