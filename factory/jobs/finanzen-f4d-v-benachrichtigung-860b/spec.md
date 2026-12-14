# Finanzen F4d-v: Benachrichtigung „Freigabe wartet“

## Ziel
Mit eingeschaltetem Vier-Augen-Prinzip warten Storno, Ausschalten des Prinzips und Jahresabschluss auf eine zweite Person, aber niemand erfährt davon: Die Oberfläche sagt „Sag ihr Bescheid – sie bekommt noch keine Nachricht.“ Danach bekommt die Rolle für Hinweise (`notify_role`) beim Antrag eine Nachricht in VereinOS, und den Satz „Sag ihr Bescheid“ zeigt die Kasse nur noch dann, wenn die Nachricht nicht ankommen konnte.

## Umfang
- `modules/finanzen/module.json`: neue Art `{"kind": "finanzen.approval", "name": {"de": "Freigabe wartet", "en": "Approval waiting"}}` in `provides.notifications`, Version **2026.11.51**. Keine neue Berechtigung (`core.notifications.send` gibt es schon), keine Migration, keine Änderung an Kern oder `sdk/`.
- `internal/notify`: `Notification` bekommt `URL` (`json:"url,omitempty"`), wie `imkerei/internal/tasknotify`.
- Neu `internal/api/approvalnotify.go` (Muster `notifyScope` in `scope.go`): nach erfolgreichem Antrag in `requestReverse`, `putSettings` (Freigabe `FOUR_EYES_OFF`) und `closeYear` (Freigabe `CLOSE_YEAR`) genau ein Aufruf `to: {role: notify_role}`, Art `finanzen.approval`, Wichtigkeit `normal`, Schlüssel `finanzen-approval-<Freigabe-ID>`, `url` = `VOS_MODULE_URL` + `/approvals` (ohne Modul-Adresse kein `url`; dazu `ModuleURL` in `api.Config`). Kontext `context.WithoutCancel(r.Context())`, Zeitlimit `notify.CallTimeout` (5 s).
- Texte (de/en, je Aktion, im Go-Code wie bei `finanzen.scope`): Titel „Freigabe wartet“; Text Storno „Ein Storno wartet auf die Bestätigung durch eine zweite Person. Offen bis TT.MM.JJJJ.“, Ausschalten „Das Ausschalten des Vier-Augen-Prinzips wartet …“, Abschluss „Der Jahresabschluss <Jahr> wartet …“. Kein Name, kein `sub`, kein Betrag, kein Grund, keine Belegnummer.
- Täglicher Lauf (`internal/daily`): nach `ExpireApprovals` sendet er jede noch `PENDING`e Freigabe erneut mit **demselben** Schlüssel. Der Kern legt bei gleichem Schlüssel binnen 7 Tagen nichts an, Freigaben laufen nach 7 Tagen ab, also gibt es keine doppelte Nachricht. Ein beim Antrag gescheiterter Aufruf wird so nachgeholt, ohne Zustand in der Datenbank. Fehler pro Freigabe nur gezählt geloggt.
- Ehrliche Texte: Die `202`-Antworten der drei Anträge (`approvalView`, `settingsRequested`) bekommen `"notified": true|false` (true nur, wenn der Kern `202` antwortete). `GET /api/me` bekommt `approval_notice: bool`: Notifier vorhanden und die letzte Antwort des Kerns auf `finanzen.approval` war keine Ablehnung (`400`/`401`/`403`). Der Wert liegt nur im Speicher, ist beim Start `true` und wird mit jedem Senden aus Anfrage oder täglichem Lauf aktualisiert.
- Oberfläche `web/finanzen`: Storno-Dialog und -Meldung, `four-eyes-card.tsx`, `pages/closing.tsx`, `pages/approvals.tsx` (`mineText` je Aktion) wählen über i18n zwischen zwei Fassungen: mit Nachricht („Wer die Rolle für Hinweise hat, bekommt eine Nachricht.“) und ohne („Sag ihr Bescheid – sie bekommt keine Nachricht.“). Die Meldung direkt nach dem Antrag richtet sich nach `notified`, alle anderen Stellen nach `approval_notice`. Das „noch“ fällt weg.
- Doku: `modules/finanzen/README.md` (Stand, Art, Empfänger, Kasten „Nach dem Update auf 2026.11.51“), `docs/hilfe/de|en/finanzen-freigaben.md` und `finanzen-einrichten.md`, `docs/finanzen-verfahren.md` (Abschnitt 16), `docs/datenschutz/finanzen.md` (Inhalt der Nachricht, 90 Tage im Kern).

## Nicht im Umfang
Nachricht bei Erledigung, Ablehnung oder Ablauf; Empfänger je Recht statt Rolle; Nachricht an die beantragende Person; Wiederöffnen (`year_reopenings`); eigene Einstellung „Rolle für Freigaben“.

## Akzeptanzkriterien
1. `vos module validate modules/finanzen/module.json` ist grün, das Manifest nennt `finanzen.approval` und Version 2026.11.51.
2. Go-Test mit `fakecore` für alle drei Aktionen: Nach dem Antrag kommt genau eine Nachricht an `notify_role` mit Art `finanzen.approval`, Schlüssel `finanzen-approval-<id>` und `url` `<VOS_MODULE_URL>/approvals`. Der Body enthält weder Grund, Betrag, Belegnummer noch `sub` des Antrags (Test mit eindeutigen Markern).
3. Go-Test: Antwortet der Kern mit `500`, `400`, hängt er länger als das Zeitlimit oder fehlt der Notifier, antwortet der Antrag trotzdem `202`, die Freigabe ist gespeichert und `notified` ist `false`. Das Log enthält nur Routenmuster und Status, keine ID und keinen Text.
4. Go-Test im täglichen Lauf: Eine `PENDING`e Freigabe wird mit demselben Schlüssel erneut gesendet, eine abgelaufene, bestätigte, abgelehnte oder zurückgezogene nicht. Zweimal hintereinander ergibt bei `fakecore` mit Entdoppelung nach Schlüssel nur eine Nachricht.
5. Go-Test: `GET /api/me` liefert `approval_notice: false`, nachdem der Kern `finanzen.approval` mit `400` abgelehnt hat, ohne Notifier ebenso, und nach einer `202` wieder `true`.
6. vitest: Storno-Dialog, Karte Vier-Augen, Abschlussseite und Freigaben zeigen mit `approval_notice: true` den Satz mit Nachricht und ohne „Sag ihr Bescheid“, mit `false` „Sag ihr Bescheid – sie bekommt keine Nachricht.“. Die Meldung nach dem Antrag folgt `notified`. de und en vollständig, kein „noch keine Nachricht“ mehr (`grep`).
7. README, Hilfe (de/en), Verfahrensdoku und Verarbeitungsverzeichnis beschreiben Art, Empfänger, Inhalt und den Handgriff nach dem Update (siehe Bedienung). `./scripts/check` ist grün.
8. `./scripts/browsercheck` für finanzen ohne neue Befunde (Seite Freigaben, Abschlussseite, 360 px, hell/dunkel).

## Sicherheit & Datenschutz
- Keine neuen Rechte. Empfänger ist nur `notify_role`. Der Kern stellt nur Konten zu, die das Modul sehen dürfen. Wer in der Rolle ist, aber nicht entscheiden darf (`mayDecide`), sieht unter `/approvals` nichts Neues. Die Nachricht verrät nur, dass und bis wann etwas wartet (beim Abschluss das Jahr).
- Ist die beantragende Person selbst in der Rolle, bekommt sie die Nachricht auch (der Kern kennt kein „alle außer“). Der Text spricht deshalb niemanden als Bestätigenden an.
- Schlüssel ohne Personenbezug (Freigabe-ID ist eine UUID). Inhalt bleibt 90 Tage im Kern, das steht im Verarbeitungsverzeichnis. Logs: keine ID, Rolle, Aktion oder Text.
- Senden geschieht erst nach dem Commit und ändert nie die Freigabe.

## Bedienung
- Kein neuer Assistent. Alle Texte über i18n (de + en), auch die Nachricht im Go-Code nach dem Muster der bestehenden Arten.
- Hilfe `finanzen-freigaben.md`: „Wer bekommt Bescheid?“ Die Rolle für Hinweise (Einrichten → Einstellungen, Vorgabe Vorstand). Tipp: Wähle eine Rolle, deren Mitglieder bestätigen dürfen. Abschalten kann jedes Konto die Art „Freigabe wartet“ in seinen Einstellungen.
- Handgriff nach dem Update (README-Kasten und Hilfe für die Administration), geprüft am Kern: Ein Update über **Verwaltung → Module** fragt wegen der neuen Art nach Zustimmung zu `provides`. Danach übernimmt der Kern das Manifest selbst (`oidc.SetManifestTx`), sonst ist nichts zu tun. Wer das Modul auf der Kommandozeile registriert hat, ruft `sudo -u vereinos vos-core oidc-client set --manifest modules/finanzen/module.json --redirect-uri /callback` erneut auf und gibt dem Modul das neue Secret. Bis dahin lehnt der Kern die Art ab (`400`), die Kasse zeigt wieder „Sag ihr Bescheid – sie bekommt keine Nachricht.“, alles andere läuft weiter.

## Festlegungen (nach Empfehlung)
- **Alle drei Aktionen** benachrichtigen dieselbe Rolle `notify_role`. Eine Rolle je Aktion bräuchte eine Migration (0019 ist belegt) und Rechte-Wissen über Rollen, das `core.roles.read` nicht liefert.
- „Keine Rolle gesetzt“ gibt es nicht: `notify_role` hat die Vorgabe `vorstand`. Ob die Rolle Mitglieder hat, sagt der Kern nicht (immer `202`). Deshalb hängt „Sag ihr Bescheid“ nur an Fällen, die das Modul sicher erkennt: kein Notifier, Ablehnung durch den Kern oder Fehler.
- Kein eigener Retry-Speicher. Das erneute Senden im täglichen Lauf mit demselben Schlüssel deckt Ausfälle ab, Entdoppelung macht der Kern.
- Synchron senden (wie `finanzen.scope`, höchstens 5 s), damit `notified` stimmt.

## Vorbild
`finanzen.scope` (Senden nach Commit, Log ohne Werte), `imkerei/internal/tasknotify` (`url` auf den Modul-Host), Hinweis „Nach dem Update“ aus `modules/imkerei/README.md`.

## Später
Erinnerung „läuft morgen ab“ (Schlüssel `finanzen-approval-<id>-expiring`); Nachricht an die beantragende Person bei Erledigung oder Ablauf (`to: {subject}`); Benachrichtigung beim Antrag auf Wiederöffnen; eigene Rolle für Freigaben.
