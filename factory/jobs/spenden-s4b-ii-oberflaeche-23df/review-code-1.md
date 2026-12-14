# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (selbst ausgeführt)

## Befunde
1. [niedrig] web/spenden/src/pages/run.tsx:`external()` – Ist `useNamedDonors` beim Öffnen der Vorschau noch nicht geladen, gilt ein Externer kurz als Mitglied und bekommt ein Adressformular; der Server ignoriert `manual` für Externe (`address_ignored`), also kein Schaden → optional: bis zum Laden der Spender die Vorschau-Schaltfläche sperren oder `external` erst nach `donors.isSuccess` auswerten.
2. [niedrig] web/spenden/src/pages/run.tsx:runParts – „Fortsetzen“ beginnt den Aufrufzähler wieder bei 1, die Grenze von 20 gilt also je Klick, nicht je Lauf. Das ist gewollt vertretbar (Mensch löst bewusst aus, Test „makes at most 20 calls“ deckt es) → kurz im Kommentar/README festhalten.
3. [niedrig] web/beitraege/src/lib/files.ts (Verhaltensänderung, geprüft) – Ein vom Nutzer geschlossenes Fenster warf in beitraege bisher `PopupBlockedError` („Pop-up blockiert“), jetzt ist es kein Fehler. Das ist fachlich richtig (Server hat die Ansicht schon protokolliert; der Folge-`invalidateQueries` in mandate.tsx läuft jetzt). Aufrufer sind korrekt angepasst, `mandates.test.tsx` deckt den Fall. Kein Handlungsbedarf.

Geprüft ohne Befund:
- Selbst-Weiterlauf: Schleife bricht bei `stopped`, `remaining === 0`, „Anhalten“ (Ref, wirkt vor dem nächsten Aufruf) und nach 20 Aufrufen; Doppelstart durch `running`-Ref verhindert; Teilfehler behält bereits Summierte und bietet „Fortsetzen“; Unmount stoppt weitere Aufrufe. `addPart` dedupliziert Ausgestellte nach id, entfernt später ausgestellte Spender aus `skipped`, dedupliziert Hinweise. Tests: 20er-Grenze, Anhalten, stopped+Fortsetzen, Summierung in Teilen, `addPart`.
- `manual` nur aus `missing[]` mit vollständig geprüftem Formular, nie aus `ready[]`; Anschriften nur im Komponentenzustand; Vorschau mit Namen nicht im Query-Cache; `confirm`/`liability_ack` erst nach beiden Häkchen.
- Gemeinsames `printout`: Fenster vor `await`, `opener = null`, Blob-URL-Widerruf (geladen/geschlossen/30 s), blockiert ohne `load`, Fehler schließt Fenster; grep zeigt keine Kopie mehr in spenden/beitraege. `requestBlob` GET sauber, `X-Proof-Id` als Rückfall.
- AK 1–10 durch Tests abgedeckt (printout, Restore leer/Fokus/Wert+1, run, proofs inkl. Tabellentest 30000/30001, numbers, rights, i18n); AK 11 durch e2e-Flow vorhanden, Lauf laut build.md grün; AK 12 bewusst offen (Mensch).
- Bekannter offener Punkt beitraege-Version/Pin: nicht bewertet, entscheidet der Mensch.

Urteil: OK
