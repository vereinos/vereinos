## Runde 1
Status: FERTIG
Commits: 9d547ba Accept signed module catalogs of other publishers
Geändert:
- `core/internal/supervisor/sshsig.go`: `validPublisher`, `publisherNamespace`, `parsePublisherSigners` (strenge /etc-Form: genau eine Hauptperson = Herausgeber, genau Namensraum `vereinos-catalog-<p>`, sonst Zeile mit Nummer und Grund weg); `allowedSigner.line` für die Zeilennummer.
- `core/internal/supervisor/signedcatalog.go`: `DefaultPublisherSigners`, `signerFiles` (zwei Anker) in `catalogSource` (jetzt mit `state`), `peekPublisher` vor der Signaturprüfung, `verifySignedCatalog` wählt Anker/Hauptperson/Namensraum nach `publisher`, `parseSignedCatalog(raw, publisher)`; `loadSignedCatalog` verlangt den Herausgeber des Ordners; Ablage `catalogs/<p>/` (`catalogDirOf`), `readPublisherCatalogs`, `mergePublishers` (Regeln 1–3, Log einmal je Stand mit ID/Herausgeber/Grund); `catalog import` erkennt den Herausgeber, Rollback-Schutz je Ordner; `catalog show [<p>]` zeigt alle bzw. einen; `signerFlags` für `--signers`/`--publisher-signers`.
- `core/internal/supervisor/catalog.go`: `catalogEntry.publisher`, `CatalogModule.Publisher` (`publisher` in `GET /v1/catalog`), `servedOnSocket` (Dritte nur, wenn von ihnen installiert), `publisherLabel` („not published by VereinOS“), `readCatalog` führt Dritte zusammen.
- `core/internal/supervisor/state.go`: `State.Publisher` (`omitempty`), `publisherName()` mit Vorgabe `vereinos`.
- `core/internal/supervisor/jobs.go`: `servedEntry` für `GET /v1/catalog/{id}` und Aufträge; Auftrag `install` für Einträge Dritter → `404 not_in_catalog`.
- `core/internal/supervisor/update.go`, `transport.go`, `codes.go`: `publisher_differs` direkt nach `findCatalog` (auch in `checkUpdatable` für `transport`), Exit 2; `--publisher-signers` bei `update`; Log nennt `publisher`.
- `core/internal/supervisor/supervisor.go`: `install --publisher`, `checkPublisher` (Exit 2 mit Herausgeber), Ausgabe mit Herausgeber, `state.json` bekommt `publisher` nur für Dritte; erneute Installation mit anderem Herausgeber (auch `--manifest`) abgelehnt; Usage-Text.
- `core/internal/supervisor/serve.go`: `--publisher-signers`.
- Tests: neu `publishers_test.go` (Akzeptanz 1–7: Zeilen-Tabelle, Signatur-Tabelle, Import/Rollback je Herausgeber, `show`, Widerruf, falscher Ordner, Merge-Tabelle inkl. `GET /v1/catalog` und `/{id}`, CLI-Install/Update mit Fake-Docker, `not_in_catalog` über den Socket, `publisher_differs` ohne Pull für `updateModule` und `checkUpdatable`); bestehende Tests an die neue Signatur von `newCatalogSource` angepasst und hermetisch gemacht (`--publisher-signers` auf eine nicht vorhandene Datei, damit nie `/etc` gelesen wird).
- `docs/supervisor.md`: Befehle/Optionen, `publisher` in `GET /v1/catalog`, neuer Unterabschnitt „Kataloge Dritter“ (Zeile anlegen mit `sudo install -m 0644 -o root`, `ssh-keygen -Y sign -n vereinos-catalog-<p>`, Prüfen, Einspielen, Vorrang, Installieren, Update, Widerruf, Restrisiken), Zustandsordner, Code `publisher_differs`. `docs/installation.md`: Absatz im Katalog-Abschnitt.
Prüfungen: ./scripts/check – grün (Exit 0, „# skipped 0“; dafür `pnpm install --frozen-lockfile` in `WT/web`, Protokoll in `WT/.cache/check.log`)
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- `publisher_differs` ist in `codes.go`/`JobCodes`, aber der Kern (`core/internal/modules/jobs.go`, `jobCodes`) kennt ihn noch nicht; Kern war außerhalb des Umfangs. Über den Socket ist der Code praktisch unerreichbar, weil `mergePublishers` für installierte IDs nur den Eintrag des gebundenen Herausgebers liefert (nur bei einem Wettlauf zwischen Lesen und Sperre). In 20b-iii-b nachziehen.
- `--publisher-signers` „bei transport“: Es gibt keinen CLI-Befehl `transport`; der Auftrag nutzt die Quelle von `serve` und damit dessen `--publisher-signers`.
- Reihenfolge der Prüfung: `peekPublisher` liest vor der Signatur nur `publisher` (lax, erster JSON-Wert); ein ungültiger Name gibt sofort einen Inhaltsfehler. Das strikte Parsen danach verlangt denselben Herausgeber; doppelte Schlüssel verhalten sich in beiden Decodern gleich (letzter gewinnt), und die Signatur deckt ohnehin alles.
- Ein gültiger Katalog von `acme`, der in `catalog/` oder `catalogs/beta/` kopiert wird, zählt dort nicht (`publisher is not …`).
- Ein unlesbares `state.json` einer ID: Einträge Dritter dafür fallen weg (`installed state unknown`), der Eintrag von VereinOS bleibt wie bisher.
- `catalog show` ohne Argument liefert Exit 2, sobald einer der Kataloge ungültig ist; die gültigen werden trotzdem ausgegeben. Text ohne Katalog jetzt „No signed module catalog of vereinos imported; …“ (bestehender Test angepasst).

## Runde 2
Status: FERTIG
Commits: f334cf3 Bind kept module data to its publisher after remove
Geändert:
- `core/internal/supervisor/state.go`: `publisherMarkName` (`secrets/<id>/publisher`), `writePublisherMark`, `readPublisherMark` (nur reguläre kleine Datei, Inhalt muss `vereinos` oder ein gültiger Herausgeber sein, sonst Exit 2 mit Hinweis auf `--purge`), `removeSecretFile` (Datei löschen, leeren Ordner auch); `removeSecretsDir` kennt die Markierung, damit `--purge` sie mitlöscht.
- `core/internal/supervisor/supervisor.go`: `removeModule` ohne `--purge` schreibt vor dem Löschen von `modules/<id>` den Herausgeber aus `state.json` (`keepPublisher`, auch `vereinos`); `installFromManifest` lehnt ohne `prev` eine Markierung eines anderen Herausgebers mit Exit 2 ab (Hinweis `vos-supervisor remove <id> --purge`), löscht sie nach `writeState`; der Text bei installiertem Modul mit anderem Herausgeber verweist jetzt auch auf `remove <id> --purge`.
- `core/internal/supervisor/ingress.go`: `removeSignInSecret` nutzt `removeSecretFile` (gleiches Verhalten).
- `core/internal/supervisor/signedcatalog.go`: `mergePublishers` loggt `reason="installed from vereinos"`, wenn die ID von VereinOS installiert ist, sonst weiter `installed from another publisher`.
- Tests: `publishers_test.go` neu `TestKeptDataStaysWithPublisher` (remove → Markierung `acme`; Neuinstallation von `acme` geht und löscht sie; nach erneutem remove lehnen `install --publisher beta` und `--manifest` mit Exit 2 ohne Pull ab; ungültige Markierung → Exit 2; `remove --purge` löscht sie, danach geht `beta`); Merge-Tabelle prüft die neuen Log-Gründe. `ingress_test.go` (`TestRemoveIngress`): ohne `--purge` bleibt jetzt `secrets/<id>/publisher`, mit `--purge` ist der Ordner weg.
- `docs/supervisor.md`: Installieren Schritt 3 und 11, Entfernen Schritt 6 und 7, „Kataloge Dritter“ (Installieren, Restrisiken inkl. Altbestand ohne Markierung), Zustandsordner-Liste.
Prüfungen: ./scripts/check – grün (Exit 0, „# skipped 0“, „✓ all checks passed“; Protokoll in `WT/.cache/check.log`)
Review-Punkte:
- Security 1 (Herausgeber neben behaltenen Daten): behoben wie oben.
- Code 1 (Log-Text in `mergePublishers`): behoben.
- Code 2 (`publisher_differs` im Kern): bewusst nicht übernommen; Kern außerhalb des Umfangs, laut Spec und Review in 20b-iii-b.
Hinweise für Reviewer:
- Die Markierung liegt in `secrets/<id>/` (privater `0700`-Ordner, wird ohne `--purge` ohnehin behalten), nicht in `modules/<id>`, das `remove` ganz löscht. Bei Modulen ohne Datenbank und Anmeldung legt `remove` dafür `secrets/<id>` neu an.
- `remove` liest dafür `state.json`; ist es unlesbar, endet `remove` ohne `--purge` jetzt mit Fehler, bevor `modules/<id>` gelöscht wird (`--purge` geht weiter). Fehlt `state.json` (abgebrochene Erstinstallation), gibt es keine Markierung.
- Daten, die vor dieser Stufe ohne `--purge` entfernt wurden, haben keine Markierung; steht als Restrisiko in der Doku.
