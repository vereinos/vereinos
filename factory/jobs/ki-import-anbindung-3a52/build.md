## Runde 1
Status: FERTIG
Commits: edfdbd1 Suggest the import column mapping with the AI gateway
Geändert:
- `core/internal/ai/tasks.go` – `MappingInput.HeaderConfirmed`; `data := !in.HeaderConfirmed || headerIsData(...)`, damit ohne Bestätigung jede unbekannte Überschrift als `p.Whole` hinausgeht.
- `core/internal/ai/ai.go` – `Service.Allowed(ctx, task)`: `ready` + Freigabe, sendet und protokolliert nichts.
- `core/internal/ai/provider.go` – Doc-Kommentar zu `ErrAddressRefused` neu umbrochen, Inhalt gleich.
- `core/internal/ai/ai_test.go` – bestehende Tests setzen `HeaderConfirmed: true`, wo sie eine bestätigte Kopfzeile prüfen; neu `TestImportMappingHeaderConfirmed` (Kriterien 1–3, Tabellentest auf `mappingPrompt`), `TestImportMappingUnconfirmedBody` (ohne Bestätigung keine unbekannte Überschrift im Anfragekörper an den Fake), `TestAllowed`.
- `core/internal/members/import.go` (+Test) – `NamesIn`: Vor-/Nachnamen aller Mitglieder (auch ausgetretener), die nach Unicode-Simple-Folding in einem Text vorkommen; dedupliziert, nie nil (Kriterium 4).
- `core/internal/clubimport/suggest.go` (neu, +`suggest_test.go`) – `SuggestStatus`, `Suggester`, `ErrSuggest*`, `Service.SuggestStatus`/`SuggestMapping` (Status zuerst, dann `NamesIn(header)`, höchstens `SampleRows` Zeilen).
- `core/internal/clubimport/clubimport.go` – `Register.NamesIn`, `Options.Suggester`.
- `core/internal/clubimport/http.go` – `GET /suggestion`, `POST /members/suggestion` (Felder `file`, `sep`, `header_confirmed`; andere `400 invalid_body`, Preview/Import nehmen `header_confirmed` nicht), Fehler 409/503/504/502; Log nur mit `code`.
- `core/cmd/vos-core/clubimport_wiring.go` (+Test) – Adapter `aiSuggester` auf `c.ai`; Fehlerübersetzung `ErrDisabled→unavailable`, `ErrBusy→busy`, `ErrTimeout→timeout`, `ErrProvider/ErrInvalidAnswer/ErrTooLarge/ErrInvalidInput→failed`, sonst (Auditfehler) 500. Wiring-Test mit echtem Gateway und httptest-Anbieter (Kriterien 5, 6) sowie Adapter-Fehlertest (Kriterium 7 mit echten `ai`-Fehlern).
- `web/app/src/lib/club-import.ts`, `pages/admin-import.tsx` (+Test) – Bereich „Mit KI zuordnen“ nur bei `available`: Hinweis mit Empfänger/Host/Land (lokal: „eigenes Netz“, Drittland-Satz), Kontrollkästchen (Standard aus, beim Dateiwechsel zurückgesetzt, nicht im Wizard-Stand), „Vorschlag holen“ (gesperrt mit `aria-busy` während des Aufrufs), Kennzeichnung „Vorschlag der KI“ je Feld bis zur Änderung, Fehlertexte für die vier Codes, HelpLink auf `/hilfe/ki#import`. Vitest deckt Kriterium 9 ab.
- `web/app/src/locales/{de,en}.json` – Texte `clubImport.ai.*`.
- `docs/datenschutz/ki.md`, `docs/import.md`, `docs/datenschutz/import.md`, `docs/hilfe/{de,en}/ki.md` (+Abschnitt `#import` in `hilfe_test.go`), `docs/browserpruefung.md` – Grenze mit `Anna-Lena;von Müller` über `Peter;Schmidt`, Bestätigung der Kopfzeile, Befüllung von `Known`, API, Hilfetext.
- `web/e2e/flows/core/import.spec.ts` – Ablauf geht durch den KI-Bereich; Status und Vorschlag per `page.route` (kein KI-Dienst wird erreicht).
Prüfungen: ./scripts/check – grün; ./scripts/browsercheck --core – 44/44 grün, `core/import` ohne Befunde (nur bekannte Hinweise: Ziele < 48 px bei Kontrollkästchen/Radios innerhalb 48-px-Labels, „Zum Inhalt springen“). Protokolle in `WT/.cache/check.log`, `WT/.cache/browsercheck-core.log`.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- `GET /suggestion` liefert Empfänger/Host/Land nur bei `available: true`, sonst leere Werte.
- `TestClubImportSuggestionWiring` setzt „ohne Freigabe“ per `UPDATE ai_settings SET tasks='[]'`, weil `ai.Set` keine leere Aufgabenliste annimmt.
- Der Vorschlag übernimmt in der Oberfläche nur Überschriften, die in der Datei stehen; zusätzlich prüft das schon `mappingParse` im Kern.
- `SUGGEST_TIMEOUT_MS` im Browser ist 90 s (Kern gibt der KI 60 s).
- Der Worktree-Branch basiert auf cca8cc5, nicht auf dem aktuellen main (31e72c4); ein Merge mit main wurde nicht gemacht.

## Runde 2
Status: FERTIG
Commits: da5d268 Merge branch 'main' into factory/ki-import-anbindung-3a52 (ohne Konflikte); 504a363 Show "no column found" as a note, wrap AI status errors
Geändert:
- `web/app/src/pages/admin-import.tsx` – „Die KI hat keine passende Spalte gefunden“ steht jetzt in einer eigenen Statuszeile im KI-Bereich (`data-import-ai-note`, `aria-live="polite"`, `text-on-surface-variant`), nicht mehr in der roten, assertiven Fehlerzeile; sie wird bei jeder Aktion und jedem Schrittwechsel geleert. Schritt „Zuordnung“ öffnet erst, wenn der KI-Status bekannt ist (`await aiStatusLoaded.current` in `readFile`), damit der KI-Bereich nicht nachträglich hineinspringt.
- `web/app/src/pages/admin-import.test.tsx` – neue Tests „kein Treffer“ (neutral, polite, keine Fehlermeldung, Zuordnung unverändert) und „Zuordnung erst nach bekanntem Status“; erwarteter Hinweistext angepasst.
- `web/app/src/locales/{de,en}.json`, `docs/import.md` – Hinweis: „Namen von Mitgliedern werden ersetzt“ / „names of members are replaced“ (das garantiert der Kern auch bei bestätigter Kopfzeile).
- `docs/datenschutz/ki.md` – zweite Grenze: keine Unicode-Normalisierung (NFC/NFD) in `NamesIn` und Pseudonymisierung, Folge bei bestätigter Kopfzeile; keine neue Abhängigkeit.
- `core/cmd/vos-core/clubimport_wiring.go` (+Test `TestAiSuggesterStatusError`) – Fehler aus `ai.Service.Get` mit `ai settings: %w` umhüllt; „nicht eingerichtet/nicht freigegeben“ gibt ausdrücklich `nil` zurück.
Prüfungen: ./scripts/check – grün (`WT/.cache/check.log`); ./scripts/browsercheck --core – 44/44 grün, nur bekannte Hinweise (`WT/.cache/browsercheck-core.log`).
Review-Punkte:
- ux-1 #1 [mittel] „kein Treffer“ als Fehler – behoben.
- ux-1 #2 [niedrig] langer Hinweissatz – Wortlaut ist in der Spec vorgegeben; nur um „von Mitgliedern“ präzisiert (security #1), sonst unverändert.
- ux-1 #3 [niedrig] Layout-Sprung – behoben (Schritt wartet auf den Status; schlägt der Status fehl, geht es ohne KI-Bereich weiter).
- security-1 #1 Hinweistext – behoben (de/en, docs/import.md).
- security-1 #2 Unicode-Normalisierung – als Grenze dokumentiert.
- security-1 #3 Ratenbegrenzung pro Konto – laut Orchestrator Backlog, nicht umgesetzt.
- code-1 #1 Fehlerkontext in `aiSuggester.Status` – behoben.
- code-1 #2 `NamesIn` ohne Limit – laut Orchestrator Backlog, nicht umgesetzt.
- ui-1 #1 Klickfläche `HelpLink` < 48 px – nicht übernommen: vorbestehende Eigenschaft der gemeinsamen Komponente, keine reine Text-/Doku-Änderung; gehört zentral in `HelpLink`.
Hinweise für Reviewer:
- Die Wartezeit auf den Status fällt nur an, wenn `GET /suggestion` langsamer ist als Dateiwahl plus Vorschau; der Status wird beim Laden der Seite geholt.
- Die Notiz-Zeile liegt im KI-Bereich und existiert nur, wenn die KI verfügbar ist (dann ist sie schon vor der Meldung im DOM, sodass Screenreader sie ansagen).
