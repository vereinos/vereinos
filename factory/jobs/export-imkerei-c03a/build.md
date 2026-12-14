## Runde 1
Status: FERTIG
Commits: 66891c8 export: hive list of the beekeeping module in the export wizard
(vorher `git merge main --no-edit`: Fast-Forward auf ce48317, keine Konflikte)

Geändert:
- `modules/imkerei/module.json` – `provides.exports` mit `hives` (Völkerliste, Recht `imkerei.staende.lesen`, 5 Spalten, `notes` personal, Vorauswahl apiary/name/status), Version 2026.11.0.
- `modules/imkerei/internal/store/hiveexport.go` (+Test) – `Store.HiveExport`: accessCTE (eigene + geteilte bei frischem Verzeichnis), ohne ARCHIVED, nur verlangte Spalten im SELECT, `total` per Skalar-Unterabfrage im selben Statement (konsistent mit der Seite), Keyset `(a.name, a.id, h.name, h.id)`, Datum als Tag in der Vereinszeitzone, Notizen > 4096 Zeichen auf 4096 mit „…“ gekürzt (Zellgrenze des Vertrags; Notizen dürfen 10 000 lang sein).
- `modules/imkerei/internal/api/clubexport.go` (+`clubexport_test.go`, `vos_test.go`, `server.go`) – `GET /vos/club-export/{kind}` hinter `Calls.Wrap`/`vosMethod(GET)`; 500 Zeilen und ≈3 MiB je Seite; Fehler nach Vertrag. Tests: `conformtest.ClubExport` (Anna mit eigenem und geteiltem Volk, `Raw`), Zugriff je Konto inkl. veraltetem Verzeichnis, Fehlercodes, Seitengröße mit langen Zellen (Fake-Store), Manifest ↔ `store.HiveExportColumns`.
- `core/internal/clubexport/{modules,clubexport,http}.go`, `core/cmd/vos-core/clubexport_wiring.go` (+Tests) – `/kinds` liefert je Modulart zusätzlich `module_name` aus dem Manifest (für den Untertitel „Aus dem Modul Imkerei“; ohne das kannte die Oberfläche nur die ID).
- `core/internal/roles/catalog_test.go` – Test nimmt das echte Imkerei-Manifest und ersetzt dessen Rechte; jetzt auch `Exports` leeren, sonst scheitert er am fehlenden Recht der Exportart statt an der Länge.
- `web/app/src/lib/club-export.ts`, `pages/admin-export.tsx` (+Test), Locales de/en – Arten aus `GET /kinds` (KINDS/KIND_SPECS/allowedKinds entfernt, `Kind = string`), Namen von Modularten aus dem Manifest (Sprache → en → de → Schlüssel), Zusatz „personenbezogen“, Hinweis bei gewählter personal-Spalte (aria-live), Formate/Statusfilter aus `/kinds`, Wiederherstellen nur wenn die Art gelistet ist, eigener Text für 502 `module_unavailable`, eigener Forbidden-Text für Modularten.
- `web/e2e/flows/core/export.spec.ts` – Abschnitt Völkerliste (Namen aus `/kinds`), „Später“ → neu öffnen → Auswahl da → „Jetzt nicht“, Wizard-Stand danach `null`; ganzer Ablauf unter `withLock('export-wizard')`, weil die vier Darstellungen dasselbe Konto teilen.
- `scripts/browsercheck`, `core/cmd/vos-core/Dockerfile.browsercheck`, `core/cmd/vos-testcore/browsercheck_test.go` – siehe Hinweis 1.
- `web/e2e/flows/core/schreibtisch.spec.ts` – erwartet jetzt die Kachel statt „Noch keine Module“ (Folge von Hinweis 1).
- Doku: `docs/export.md` (Völkerliste, wer was sieht, ARCHIVED fehlt, `module_name`, Bedienung, Später-Liste), `modules/imkerei/README.md` (Abschnitt „Export für den Verein“), `docs/browserpruefung.md` (Ablauf core/export, Aufbau mit Volume und Neustart, core/schreibtisch), `sdk/pflicht-endpunkte.md` (Imkerei besteht ClubExport).

Prüfungen: `./scripts/check` – grün. `./scripts/browsercheck --core` (alle Abläufe) – grün, 44/44, Bericht `WT/.cache/browsercheck/20261110T112952Z/`.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
1. **Annahme der Spec traf nicht zu:** Im `--core`-Lauf wurde die Imkerei erst *nach* dem Start des Kerns per `docker exec` registriert; der Kern liest Rollen-Katalog und Routen nur beim Start, also kannte er `imkerei.staende.lesen` nicht und `/kinds` ließ die Völkerliste weg (auch für den Admin, `HasRight` prüft den Katalog). Lösung ohne Produktänderung: `/data` ist jetzt ein Docker-Volume des Laufs (statt tmpfs, am Ende `docker volume rm`; Besitzer/Modus 0700 aus dem Image), ein erster Start legt die Datenbank an, dann `oidc-client set`/`ingress set` als Einmal-Container, dann der eigentliche Start. Folge: Der Schreibtisch zeigt nun eine Imkerei-Kachel, `core/schreibtisch` wurde angepasst. Beide Starts gehen ins Roh-Log; der erste Einmal-Code ist nach dem Neustart ungültig und steht ebenfalls geschwärzt (`code=<geschwärzt>`) in core.log.
2. **502-Text:** `/<art>/check` fragt das Modul nicht; `module_unavailable` kommt in der Praxis erst beim eigentlichen Download, den der Browser per Navigation lädt. Der neue Text greift also nur, wenn der Kern die Prüfung mit 502 beantwortet (vitest deckt das ab). Den Download per fetch abzufangen oder `check` die erste Seite holen zu lassen wäre ein eigener Schritt.
3. **Cursor ≤ 256 Zeichen:** Namen dürfen 200 Zeichen haben; passt der volle Sortierschlüssel nicht in 256 Zeichen base64url, enthält der Cursor nur die Volk-ID und die nächste Seite schlägt den Schlüssel nach (nur unter den sichtbaren Völkern). Ist das Volk inzwischen gelöscht/unsichtbar: `400 invalid`, der Kern bricht ab. Wurde es zwischen zwei Seiten umbenannt/verschoben, kann es (nur in diesem Langnamen-Fall) eine Lücke oder Doppelung geben.
4. Notizen werden bei > 4096 Zeichen gekürzt (in docs/export.md und README genannt).
5. Logs: weder Subject, Cursor noch Zellen; `vosFail` loggt nur den Pfad (Test prüft, dass keine Query im Log steht).
