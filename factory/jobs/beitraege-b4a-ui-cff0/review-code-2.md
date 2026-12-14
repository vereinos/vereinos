# Code-Review Runde 2
Prüfungen: ./scripts/check – grün
## Befunde
1. [niedrig] modules/beitraege/internal/coredir/coredir.go (`all`, `failed`) – Während eines Ausfalls bleibt `fetched` alt, daher fragt jeder Zugriff den Kern erneut an (unter dem Listen-Mutex, begrenzt durch das Zeitlimit). Das war schon in Runde 1 so und ist durch `StaleFor` jetzt auf 15 Minuten begrenzt. → vertretbar, kein Handlungsbedarf.
2. [niedrig] coredir.go – Der Cache wird erst beim nächsten Zugriff verworfen, nicht per Timer. Er wird danach nie mehr ausgeliefert, und build.md nennt das offen. → ok.

Geprüft ohne Beanstandung:
- `StaleFor`: Der Cache antwortet nur bei Transportfehler, Zeitlimit oder 5xx und höchstens 15 Minuten nach dem letzten brauchbaren Abruf (`ok`). Bei 401, 403, 4xx, Vertragsbruch oder abgelaufener Frist werden `ids`/`pages` verworfen und `ErrUnavailable` kommt zurück. `ok` wird von `ForgetMember` nicht zurückgesetzt. `refresh` ändert den Zustand erst am Ende, ein Teilfehler lässt den Cache also unverändert. Die Fehlertypen entpacken über `errors.Is` weiter nach `ErrUnavailable`.
- Tests: `TestMembersStale` (Tabelle mit 500, 503, 502 an der Grenze, 504 danach, 401, 403, 404) und `TestMembersStaleTransport` prüfen Verhalten, nicht Implementierung. Das gilt auch für den Fall, dass der Cache danach wirklich weg ist.
- Datenschutz: Datenschutzseite, README und `register_cache` (de/en) beschreiben die Frist übereinstimmend.
- charge-run: Die Links zu /rates und /payers stehen nur an den beiden passenden Hinweisen. Die Zielhöhe beträgt 48 px, die Texte laufen über i18n (de/en), der Test prüft die Links. Der Bestätigungstext verweist nicht mehr auf Stornieren, das gehört zu B4b.
- Gesamtstand gegen main: Die Akzeptanzkriterien 1–12 sind laut Diff, Tests und build.md abgedeckt. Check ist grün, Browsercheck 20/20 und der Image-Test laufen laut build.md grün, ich habe sie nicht erneut ausgeführt. Die chat- und imkerei-Builds mit dem geänderten Lockfile hat der Builder geprüft (Hinweis aus Runde 1).

Urteil: OK
