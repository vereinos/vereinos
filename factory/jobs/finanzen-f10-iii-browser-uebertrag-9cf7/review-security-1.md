# Security-Review Runde 1
## Befunde
Keine.
## Ohne Befund geprüft
- Umfang: `git diff main...HEAD --name-only` enthält nur `docs/browserpruefung.md` und `web/e2e/flows/finanzen-vorjahr/{abschluss.spec.ts,known.ts,setup.ts,uebertrag.spec.ts,years.ts}`. Kein Produktivcode (core/, sdk/, modules/, web/finanzen, web/ui), kein Testkern, keine Skripte (scripts/), kein packaging/, keine Dockerfiles, keine Abhängigkeiten (package.json/pnpm-lock.yaml unverändert).
- Paket: web/e2e ist ein eigenes Workspace-Paket und nicht Teil von `pnpm build` nach core/internal/webui/static; scripts/release und packaging/ verweisen nicht auf web/e2e. Nichts aus dem Diff gelangt ins .deb.
- Zugriff/Grenzen: Die Tests nutzen nur die Oberfläche und lesende `fetch` auf eigene Modul-APIs (`/api/accounts`, `/api/entries`, `/api/years/...`) im Seitenkontext, mit der Sitzung der Testperson; Personenwechsel nur über das bestehende Testkern-Cookie `vos_testcore_person`. Keine Umgehung von Rechten, keine neuen Hintertüren.
- Eingaben: Keine Shell-, Pfad- oder SQL-Konstruktion; URL-Parameter über `encodeURIComponent`, RegExp nur aus eigenen i18n-Texten.
- Testdaten erfunden und ohne Personenbezug: Gründe „Anfangsbestand vertippt“, „Anfangsbestand geschätzt“, „Anfangsbestand vor der Zählung geschätzt“, „Probe aufgeräumt“, Buchungstext „Material Probe <slot>“, Kassen `K1`/`B1` „Barkasse“/„Girokonto“; die Prüfernamen (Ina, Ole, Anna) stammen aus dem bestehenden Testkern.
- Geheimnisse: Keine Schlüssel, Tokens oder Passwörter im Diff; Screenshots/Berichte (`vos.check`, Druckfenster) zeigen nur diese Testdaten. Die Dokumentation nennt keine Interna außer Testwerkzeug-Abläufen.
- Härtung: Die beschriebenen Container-Flags des Vorjahr-Durchgangs (read-only, `--cap-drop ALL`, internes Netz) bleiben unverändert; der Diff fasst scripts/browsercheck nicht an.
Urteil: OK
