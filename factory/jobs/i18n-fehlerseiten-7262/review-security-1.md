# Security-Review Runde 1
## Befunde
(keine)
## Ohne Befund geprüft
- Übersetzungen als fremde Eingabe: alle Texte aus `i18n.T` landen als `string` in `html/template` (`core/internal/ingress/page.go`, `core/internal/oidc/errorpage.go`) und werden im HTML-Text-Kontext escapt; kein `template.HTML`, `template.URL` o. ä. für Übersetzungen (`grep template.HTML` ohne Treffer, nur der bisherige `template.CSS(pageStyle)` aus einer Konstante). Nachweis: Golden-Dateien zeigen `club&#39;s` statt `club's`.
- Keine Übersetzung im Attribut-, URL-, Style- oder Skript-Kontext: `href` kommt im Proxy weiter nur aus `home` (Konfiguration `public_url`, mit `&`/`"` im Golden-Test escapt), in der OIDC-Seite fest `"/"`; `<title>` ist RCDATA-Kontext und wird ebenfalls escapt.
- Platzhalter: `i18n.T(..., nil)` ruft `fill` ohne Variablen auf, ein `{{x}}` aus Weblate bliebe nur Text und würde escapt; AK-4-Tests prüfen leer/`{{`.
- CSP: `pageStyle` und damit der Hash unverändert, Golden-Test vergleicht gegen feste Konstante `goldenCSP`; OIDC-Seite weiter `default-src 'self'; frame-ancestors 'none'`. Übrige Header (`nosniff`, `X-Frame-Options`, `Referrer-Policy`, `no-store`) im Proxy unverändert.
- Keine Interna: Texte wörtlich wie vorher; der Admin-Hinweis `vos-core ingress list/set` bestand schon und ist dokumentiert. `{{.Code}}` ist weiter nur der feste OAuth-Code bzw. Rückfall auf `server_error`-Text.
- Startverhalten: Locale-Dateien eingebettet, `mustLoad` panict beim Start; Go initialisiert `i18n` vor `ingress`/`oidc`, die Paketvariablen sind also gefüllt. Fehlender Schlüssel ergäbe nur den Schlüsselnamen, kein Laufzeitfehler; per `i18n.Has`-Test abgedeckt.
- Keine neuen Abhängigkeiten (go.mod/go.sum unverändert), keine personenbezogenen Daten, keine Logs, keine neuen Endpunkte oder Rechte.
- Tests `ingress`, `oidc`, `i18n` grün; `git diff d70bcae -- …/testdata` enthält nur die erlaubte `&#39;`-Zeile in den acht Proxy-Golden-Dateien.
Urteil: OK
