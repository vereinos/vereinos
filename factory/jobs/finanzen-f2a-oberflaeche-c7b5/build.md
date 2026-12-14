## Runde 1
Status: FERTIG
Commits: b472bec4 finanzen: web UI for cash book, booking, reversal, drafts (F2a-i)
Geändert:
- `web/finanzen/**` (neu, `@vereinos/finanzen`): Oberfläche nach dem Muster `web/spenden`. Kopiert aus spenden: `modal`, `confirm-dialog`, `field` (um `suffix` für Screenreader erweitert), `page` (ohne Breadcrumbs), `states`, `message`, `form-dialog`, `layout`, `app-nav`, `top-bar`, `lib/{session,navigate,online,title,topbar,wide}`, Test-Helfer, `sw.js`, `vite.config.ts`. Neu: `pages/ledger.tsx` (Kassenbuch), `pages/book.tsx` (Buchen, Entwürfe, Erfolgsansicht), `components/{area-chip,entry-list,reverse-dialog,draft-list,restore-banner,banners}.tsx`, `lib/{api,errors,money,format,rights,nav,names,booking}.ts`, Locales de/en, zehn Testdateien (186 vitest).
- `modules/finanzen/internal/webui/` (neu): aus spenden kopiert, ohne Style-Hashes; Tabellentest mit `/book`, `/book?draft=`, `/?account=&year=`.
- `modules/finanzen/internal/api/server.go`: nur `Today()` im Store-Interface, `CorePublicURL`/`UI` in der Config, `/` an die UI statt `not_found`, eine Zeile `GET /api/me` in `routes()`; Handler und `origin` in neuer Datei `ui.go` (getrennt von F1c/F1d).
- `modules/finanzen/internal/api/{ui_test.go (neu), env_test.go, api_test.go, vos_test.go}`: Rollentest `/api/me` (401/403/genau drei Felder, Tag in Berlin), Shell-Test; env mit leerer UI; `vos_test` prüft `/api/unknown` statt `/` und im README „## Oberfläche“ statt „noch ohne Oberfläche“.
- `modules/finanzen/cmd/finanzen/{main.go,image_test.go}`: `CorePublicURL` = Issuer; Image-Test prüft Shell und npm-Pakete in Lizenzen/SBOM.
- `modules/finanzen/{Dockerfile,Dockerfile.inputs,Dockerfile.dockerignore}`: Web-Stufe (nur `ui` und `finanzen` package.json), npm-Lizenzen und SBOM; Kommentar „no web UI yet“ ersetzt.
- `modules/finanzen/module.json`: Version 2026.11.6.
- `modules/finanzen/README.md`: neuer Abschnitt „## Oberfläche“, Stand-Satz und Image-Zeile angepasst (sonst nichts).
- `docs/hilfe/{de,en}/finanzen.md` (neu) mit `#kassenbuch #buchen #bereich #storno #entwuerfe #wiederherstellung`; `docs/hilfe/hilfe_test.go` (Pflichtanker, Seitenliste, UI-Links von `web/finanzen`).
- `docs/datenschutz/finanzen.md`: Stand-Satz „ohne Oberfläche“ ersetzt, ein Satz zu Gerät/Adressen.
- `docs/browserpruefung.md`, `scripts/browsercheck`, `core/cmd/vos-testcore/browsercheck_test.go`: `--module finanzen` mit sechs Rechten, `-members-optional`, Datenschlüssel und Restore-Markierung; Testfall `TestBrowsercheckFinanzen`; drei Tabellenzeilen.
- `web/e2e/flows/finanzen/{steps.ts,wiederherstellung,buchen,storno}.spec.ts` (neu); `web/e2e/Dockerfile(.dockerignore)` mit Locales und package.json von finanzen.
- `scripts/check` (i18ncheck nimmt `web/finanzen/src/locales`), `web/pnpm-workspace.yaml`, `web/package.json` (build), `web/pnpm-lock.yaml` (nur der Importer), `.gitignore` (static).
Prüfungen: ./scripts/check – grün (`# skipped 0`, „✓ all checks passed“; inkl. web typecheck/vitest, i18ncheck, `vos module validate` 2026.11.6, `TestDockerfileInputs`). `./scripts/browsercheck --module finanzen` – Exit 0, 16/16 grün (finanzen/wiederherstellung, buchen, storno, sdk/nav; je 360 px/Desktop, hell/dunkel). `docker build -f modules/finanzen/Dockerfile .` baut; `LICENSE-3RD-PARTY` enthält react-dom, SBOM `pkg:npm/react-dom@19.3.1` (von Hand geprüft; `TestImage` mit `VOS_FINANZEN_IMAGE_TEST=1` nicht ausgeführt, er braucht lokales Go mit Docker-Host-Netz).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- `web/ui` ist **unverändert**; keine Versionen anderer Module geändert. Aber: `web/pnpm-lock.yaml` und `web/pnpm-workspace.yaml` bekommen den Importer `finanzen` – beide stehen in den `Dockerfile.inputs` von spenden/beitraege/imkerei/chat, deren `SOURCE_DATE_EPOCH` (nicht der Inhalt) sich also beim nächsten Release verschiebt, wie schon bei S4a.
- `packaging/unreleased-modules` und `packaging/module-images.json` unverändert.
- Konflikte mit F1d/F1c: in `server.go` nur Store-Interface (+`Today()`), Config (+2 Felder), `New` (UI statt 404-Handler) und eine Route-Zeile; README nur eigener Abschnitt vor „## Rechtsrahmen“ plus Stand-Satz; Dockerfile Web-Stufe. Der Stand-Satz im README und in `docs/datenschutz/finanzen.md` dürfte beim Merge mit F1d kollidieren.
- Kontenreihenfolge kommt vom Server nach Kürzel; Vorgabekonto im Formular ist das aus `?account=`, sonst das erste aktive. Die Browser-Abläufe wählen das Girokonto deshalb ausdrücklich.
- Bereichs-Chip: Zustand je Position `area: null` (Vorschlag) oder von Hand; Vorschlag = Kategorie, sonst Konto (`lib/booking.ts` `lineArea`). Beim Fortsetzen eines Entwurfs gilt ein gespeicherter Bereich als „von Hand“, wenn er vom Vorschlag abweicht.
- Entwurf-Query hat den Schlüssel `['draft', id]` (nicht unter `['drafts']`), sonst lädt das Auffrischen der Liste nach „Entwurf buchen“ den gelöschten Entwurf neu (404 in der Konsole; in der Browserprüfung gefunden, Test in `drafts.test.tsx`).
- Storno-Tag: Vorgabe heute, bei einem abgelaufenen Jahr der 31.12. des Jahres der Buchung (Spec sagt „Vorgabe today“; heute läge dann außerhalb des erlaubten Jahres).
- Wiederherstellungs-Dialog: Felder mit dem Vorschlag vorbelegt (anders als spenden, dort leer), weil die Spec „Vorschlag, editierbar“ verlangt; Tabelle mit sr-only-Labels je Feld.

## Runde 2
Status: FERTIG
Commits: bca15fcc Merge branch 'main' into factory/finanzen-f2a-oberflaeche-c7b5 · ad9e3c12 finanzen: wrap area chip, setup hint, restore cards (F2a-i review)
Geändert:
- Merge mit main (F1d, F1d-ii): einziger Konflikt `modules/finanzen/module.json` → Version 2026.11.8; README-Stand-Satz auf **F1d-ii** mit Oberfläche F2a-i und „Jahresübersicht und Kassenbericht mit Druck (F1d, F1d-ii)“ zusammengeführt; `vos_test.go`, `server.go` und die README-Abschnitte ohne Konflikt automatisch gemergt.
- `web/finanzen/src/components/area-chip.tsx`: Wert als umbrechender Text, natives `<select>` unsichtbar darüber (`-inset-px`, damit das Ziel 48 px bleibt); am Handy volle Breite, ab `sm` `w-fit`.
- `pages/ledger.tsx`, Locales: leerer Zustand mit „übernimmt vorerst die Administration; eine Oberfläche dafür folgt“ und Hilfelink „Wie wird die Kasse eingerichtet?“ → `#kassenbuch`; „Buchen“ steht dort nicht (war schon so, jetzt in beiden Leer-Tests geprüft).
- `components/restore-banner.tsx`: unter 840 px (`useWide`) je Paar eine Karte mit sichtbarem Feld-Label, darüber Tabelle wie bisher; `dialogText` um den Satz zum Vorschlag ergänzt.
- `components/reverse-dialog.tsx`: Hinweis `reverse.dayLastOfYear` unter dem Datumsfeld, wenn das Jahr der Buchung vorbei ist.
- `components/draft-list.tsx`: „Fortsetzen“ zeigt bei Sperre per `aria-describedby` auf die Banner-Notiz (Stornieren hatte es schon, jetzt per Test belegt).
- `lib/booking.ts`, `types.ts`: `draftPayload` lässt `area` weg, wenn leer (`LineInput.area` optional).
- Locales de/en: `cash_negative` „vielleicht fehlt noch eine Einnahme davor“, `restore.askClose` „meist die Rolle „Kassenwart““.
- `docs/hilfe/{de,en}/finanzen.md`, `modules/finanzen/README.md`: Einrichtung vorerst durch die Administration, Storno-Vorgabe 31.12. bei vergangenem Jahr als Abweichung, Restore-Felder vorbelegt/als Karte.
- Tests: ledger, reverse, restore (Karten/Tabelle, Sperrgrund an Stornieren und Fortsetzen, askClose), drafts (Entwurf ohne `area`).
Prüfungen: ./scripts/check – grün (fail 0, skipped 0); ./scripts/browsercheck --module finanzen – 16/16 grün (erster Lauf rot: unsichtbares Select 46 px hoch, mit `-inset-px` behoben).
Review-Punkte:
- UI 1 (mittel, Chip abgeschnitten): behoben.
- UI 2 (niedrig, Restore-Tabelle 360 px): behoben (Karten unter 840 px statt der vorgeschlagenen 600 px, weil das Modul nur diese eine Breitengrenze kennt).
- UI 3, 4: keine Änderung verlangt.
- UX 1 (mittel, leerer Zustand): behoben. **Merken für F2a-ii:** Der Satz „eine Oberfläche dafür folgt“ in `ledger.emptyText` (de/en), in `docs/hilfe/*/finanzen.md` und im README muss mit F2a-ii wieder raus.
- UX 2, 3, 4, 5, 6: behoben. UX 7: keine Änderung verlangt.
- Code 1 (niedrig, `area: ''` im Entwurf): behoben. Code 2: kein Handlungsbedarf.
Hinweise für Reviewer: Das Select des Chips ist per `opacity-0` unsichtbar, aber fokussier- und bedienbar; Fokusring über `focus-within` am Chip, sichtbarer Wert ist `aria-hidden`, das Label bleibt per `htmlFor` am Select. Screenshot: .cache/browsercheck/20261126T083755Z/screenshots/finanzen/buchen/mobile-hell/buchen/05-ausgabe-aufgeteilt.png.
