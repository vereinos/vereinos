# Stand der Fabrik

Die einzige Übergabedatei: Eine neue Sitzung liest zuerst `docs/projektfuehrung.md`, dann diese Seite. Einzelheiten stehen im Backlog, nicht hier.

## Stand 2026-12-23

## Wo stehen wir

- **Release 2026.12.5** ist „Latest“ auf GitHub. **2026.12.6** ist signiert und bleibt **Vorabversion** (Entscheidung 2026-12-21).
- **Nächstes Release: „Umsteigen“.** Die Nummer bekommt es beim Erscheinen. `2026.12.7` bleibt für Sicherheitsupdates (`docs/versionen.md`).
- Seit dem 18.12. gemergt: Fähigkeiten im Manifest (Baustein 1, `cb0a70b86`), Backup-Schlüssel im Browser, Versionsanzeige, „Öffnen“ auf der Karte gesperrt, Check auf GitHub in fünf Teilen (rund 6 statt 16 Minuten), wacklige Tests behoben (`e5b6768d4`), `parse5` angehoben.

## Was läuft

Laufende Jobs stehen in `factory/backlog.md` als `- [~] … (job <id>)` und auf `factory/board.json`. Geparkt: Worker-Sperre (der Zweck ist mit Baustein 1 erreicht, Rest im Backlog).

## Was ist offen

- **Mitgliederimport (Issue 36):** Kurz-Spec liegt zur Freigabe vor (`dist/kurz-spec-mitgliederimport.md`, nicht in Git). Kein Bau vor dem Ja.
- Weitere Bausteine „Umsteigen“: Import-Dienst (37), UI-Paket (38, Kurz-Spec vorhanden, nichts veröffentlicht), Modul-Vorlage (39), Doku (40), Probelauf `rettungshunde` (41), Mailversand-Hinweis (42), Update-Hinweis (47), Horst-Probe (48). Je Baustein erst eine Kurz-Spec.
- Backlog „Pflicht fürs nächste Release“: 19 offene Zeilen, davon 8 teilweise (Stand je Zeile dort).
- **Abnahme vor dem Release:** `docs/abnahme-debian-vm.md`, Schritte 1–11, 12.1–12.5 und 13. Noch nichts davon für „Umsteigen“ gelaufen. 12.6 erst beim Schnittstellen-Release.
- Vor dem Veröffentlichen von Modulen mit Vertrag 2: `packaging/catalog-floor` anheben; danach Fingerabdrücke der Module eintragen.
- Nächster Sammeljob: wacklige Stellen (Nr. 1–4 zuerst), Folgen aus Baustein 1 und Teil 1.
- „Nachträglich prüfen“ in `factory/backlog.md`: 30 offene Zeilen.
- Ideen ohne Beschluss: `factory/ideen.md`; Entscheidungen fürs spätere Release: `factory/entscheidungen-spaeter.md`.
- Nicht anfassen: die Docker-Anmeldung für ghcr.io auf dem Rechner des Maintainers ist veraltet; der Release-Bau läuft mit leerer `DOCKER_CONFIG` anonym.

## Was entscheidet der Maintainer

- E10 Kurz-Spec Mitgliederimport freigeben (fünf Fragen darin).
- E11 Abschlusstexte für die Issues 32 und 33.
- E12 Hetzner-Testserver für die Abnahme von „Umsteigen“ bereitstellen, wenn es so weit ist.
- E8 (GitHub-Release `v2026.12.6` zu „Latest“) ist durch die Entscheidung vom 2026-12-21 erledigt, E9 (Server zurücksetzen) durch den bestandenen `get.sh`-Test.

## So aktualisieren

Der Orchestrator pflegt diese Datei am Ende jeder Sitzung:

1. Datum unter „Stand“ setzen.
2. „Wo stehen wir“: was seit dem letzten Stand gemergt oder veröffentlicht wurde (`git log --oneline`, `git tag`), nur große Etappen.
3. „Was läuft“ bleibt ein Verweis; laufende Jobs nie hier auflisten.
4. „Was ist offen“: Anzahl offener Nachprüfzeilen neu zählen, Erledigtes streichen.
5. „Was entscheidet der Maintainer“: Erledigtes streichen, Neues mit der nächsten freien Nummer (E5, E6, …) anfügen, Nummern nicht neu vergeben.
6. Unter 60 Zeilen bleiben, keine Namen, Adressen oder Hostnamen. `./scripts/check` prüft die Datei mit `fab scan`.
