# Kern: 403-Antworten nennen das fehlende Recht

## Ziel
Wer im Kern ein `403 forbidden` bekommt, erfährt heute nicht, welches Recht fehlt. Die CLI rät deshalb je Befehl (`errStandForbidden`, `supervisorAPIError`, `errLeaveForbidden` …), oder sie gibt eine allgemeine Meldung aus. Danach nennt der Kern das fehlende Recht maschinenlesbar aus einer zentralen Hilfsfunktion, und `describe()` in der CLI macht daraus für jeden Befehl eine Meldung wie „not allowed: this needs the right core.roles.read“.

## Umfang
- **Format** (Kern-API `/api/v1/*` und Kern-eigene Pfade, nicht der Modulvertrag): `403 {"error":"forbidden","rights":["core.system.read","core.modules.manage"],"any":true}`. `rights` sind die **fehlenden** Rechte, sortiert und ohne Doppelte. `any:true` heißt, dass eines davon genügt. Fehlt `any` (oder ist es false), werden alle gebraucht. Ohne bekanntes Recht bleibt die Antwort wie bisher `{"error":"forbidden"}`.
- **`core/internal/access`:** Typ `ForbiddenError{Rights []Right; Any bool}` mit `Is(target) bool` für `ErrForbidden`. Damit bleiben alle bestehenden `errors.Is(err, access.ErrForbidden)` gültig. Konstruktoren `Forbidden(rights ...Right) error` und `ForbiddenAny(rights ...Right) error`. Dazu `WriteForbidden(w http.ResponseWriter, err error)`: schreibt 403 mit `Content-Type: application/json` und dem Format oben. Rechte nimmt es nur aus einem `*ForbiddenError` in der Kette (`errors.As`), sonst kommt die nackte Form. Andere Header setzt es nicht, `Cache-Control` setzen die Handler wie bisher. Tabellengetriebene Tests.
- **`core/internal/roles/authorizer.go`:** Ohne das Recht gibt es `access.Forbidden(right)` zurück statt `access.ErrForbidden`.
- **Zusammengesetzte Prüfungen:** `modules/handler.go` `mayRead` gibt `ForbiddenAny(SystemRead, ModulesManage)` zurück. `cmd/vos-core/stand_wiring.go` prüft beide Rechte und meldet alle fehlenden mit `Forbidden(...)`, nicht nur das erste. Weitere Stellen mit „A oder B“ findet der Bau beim Durchgang (`grep -rn "Authorize(r" core`) und behandelt sie genauso.
- **Durchgang:** Jede Stelle, die heute wegen `access.ErrForbidden` `writeError(w, 403, "forbidden", …)` schreibt (rund 27 in `core/internal/*` und `core/cmd/vos-core`), ruft stattdessen `access.WriteForbidden(w, err)` auf. Die paketeigenen `writeError` bleiben für alle anderen Codes.
- **Bewusst nackt** bleiben 403 aus Regeln gegen Rechteausweitung (`roles.MayAssign`/`MayWithdraw`, Sperren, Austritt, Löschen bei fremden Rollen) und `clubexport.wizardAccess` (dort „irgendein Recht einer Datenart“, das wäre eine lange Liste ohne Nutzen). Sie liefern bare `ErrForbidden` und damit automatisch `{"error":"forbidden"}`.
- **CLI `core/cmd/vos`:** `apiError` bekommt `rights []string` und `any bool` (aus `statusError`). `describe()` macht bei `403 forbidden` mit Rechten daraus: ein Recht → „not allowed: this needs the right X; ask an administrator“, `any` → „… needs one of the rights X or Y …“, sonst → „… needs the rights X and Y …“. Ohne Rechte bleibt die heutige allgemeine Meldung. Rechte erscheinen als technische Namen, so wie `vos roles` sie zeigt (keine Übersetzung, die CLI ist englisch).
- Entfernt werden `errStandForbidden` und der 403-Zweig in `supervisorAPIError`. `errLeaveForbidden`, `errEraseForbidden` und `errImportLeaveForbidden` greifen nur noch bei 403 **ohne** Rechte, also dann, wenn es an der Rechteausweitung liegt. Mit Rechten gilt `describe()`.
- **Doku:** `docs/rollen.md` bekommt einen kurzen Abschnitt „Antwort bei fehlendem Recht“ (Format, wann nackt, was preisgegeben wird). Dazu ein Satz in `docs/cli.md` und `docs/stand.md` (Meldung nennt fehlende Rechte).
- Annahmen: Kern und CLI kommen aus demselben Release. Die CLI verträgt trotzdem alte Antworten ohne `rights`. Keine Migration, keine neue Abhängigkeit, kein neues Recht.

## Nicht im Umfang
- `sdk/contracts/vos-error.v1.json` und Fehler der Module (`/vos/*`): Der Vertrag gilt für Modul-Antworten und bleibt unverändert.
- 403 mit anderen Codes (`reauth_required`, `forbidden_origin`, `second_factor_required`, `origin_mismatch`, `not_for_terminal`) sowie `moduledir` (Rückkanal-Client mit Client-Berechtigung, kein `access.Right`).
- Oberfläche: Die Seite „Dafür fehlt dir die Berechtigung“ nennt das Recht noch nicht (siehe Später).
- Ingress, MCP-Werkzeuge (eigene Fehlerform im MCP-Protokoll).

## Akzeptanzkriterien
1. `access`-Test: `errors.Is(access.Forbidden(access.RolesRead), access.ErrForbidden)` ist true, auch eingepackt mit `%w`. `WriteForbidden` liefert für `Forbidden(b, a, a)` den Body `{"error":"forbidden","rights":["a","b"]}`, für `ForbiddenAny(...)` zusätzlich `"any":true`, für bares `ErrForbidden` und für ein beliebiges anderes Error genau `{"error":"forbidden"}`. Status 403, JSON-Content-Type.
2. `roles`-Authorizer-Test: Ohne Recht ist der Fehler ein `*access.ForbiddenError` mit genau dem geprüften Recht. Bei nicht angemeldet bleibt es `ErrUnauthenticated`, und es werden keine Rechte genannt.
3. Handler-Test (z. B. Rollen-API, `GET /api/v1/roles` ohne `core.roles.read`): Die Antwort ist `403 {"error":"forbidden","rights":["core.roles.read"]}`. Ohne Anmeldung kommt weiter `401 unauthenticated` ohne Rechte.
4. Modulliste ohne beide Rechte: `rights` = `core.modules.manage` und `core.system.read`, `any:true`. `GET` auf den Stand mit nur `core.system.read`: `rights:["core.roles.read"]` ohne `any`, ohne beide Rechte: beide.
5. Rechteausweitung (z. B. Konto mit `admin` sperren ohne selbst `admin`, Austritt dafür eintragen): weiter genau `403 {"error":"forbidden"}`. Wer das Grundrecht nicht hat, bekommt das Grundrecht genannt, bevor das Zielobjekt gelesen wird. Ein Test für den Austritt belegt diese Reihenfolge.
6. Objekt-Sichtbarkeit bleibt 404: Bestehende Tests, die für fremde oder unbekannte Objekte 404 erwarten, laufen unverändert grün.
7. `grep -rn '"forbidden"' core/internal core/cmd/vos-core --include=*.go | grep -v _test` findet nur noch `access.WriteForbidden`, die paketeigenen `writeError`-Definitionen und `moduledir`. Jede verbliebene Stelle ist in `build.md` begründet.
8. CLI-Tests mit Testserver: Bei 403 mit einem Recht, mit `any` und mit zwei Rechten ohne `any` stehen die drei Meldungsformen auf stderr, Exit 1. Bei 403 ohne Rechte bleibt die bisherige allgemeine Meldung. `vos stand show` bei 403 nennt die fehlenden Rechte aus der Antwort, `errStandForbidden` gibt es nicht mehr. `vos members leave` mit nacktem 403 zeigt weiter `errLeaveForbidden`, mit `rights` die allgemeine Meldung.
9. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Preisgegeben werden nur Rechtsnamen, die der Handler fest im Code prüft (Konstanten aus `access` oder Modulrechte aus dem bestätigten Manifest), nie Werte aus der Anfrage. Diese Namen stehen ohnehin in der Doku. Keine Rollen, keine Konten, keine Objekte, keine personenbezogenen Daten.
- Rechte werden erst nach erfolgreicher Anmeldung genannt. 401 bleibt ohne Rechte, die Reihenfolge Identify → Recht → Objekt bleibt unverändert.
- Kein Hinweis auf fremde Objekte: Sichtbarkeitsprüfungen bleiben 404, und 403 aus Ausweitungsregeln bleiben nackt. So verrät die Antwort nicht, dass ein Zielkonto z. B. `admin` hat (`docs/rollen.md`, Austritt).
- Nur die fehlenden Rechte werden genannt, nicht die vorhandenen. Keine Logs mit Rechten oder Konten, das Prüfprotokoll bleibt unverändert.

## Vorbild
hitobito und OpenJVerein melden „keine Berechtigung“ ohne Details. GitHub nennt bei fehlenden OAuth-Scopes die nötigen Scopes im Header (`X-Accepted-OAuth-Scopes`). Wir übernehmen die Idee „nur den benötigten, öffentlich dokumentierten Namen nennen“, aber im JSON-Body wie unsere übrigen Fehlercodes.

## Später
- Oberfläche: `ApiError` liest `rights`, und „Dafür fehlt dir die Berechtigung“ nennt das Recht mit übersetzter Bezeichnung über i18n.
- Dasselbe Format für Ingress und Modulrechte an Modulpfaden. Danach eventuell `vos-error.v1` erweitern.
- `clubexport.wizardAccess` mit einer knappen Form („irgendein Exportrecht“).
