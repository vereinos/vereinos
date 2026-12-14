# Recherche: Modul „Vereinsseite“

Stand: 2026-12-14. Nur Recherche, kein Bau. Kennzeichnung: **[B]** = belegt (Quelle unten), **[V]** = Vermutung oder eigene Einschätzung, vor dem Bau prüfen.

## 1. Was das Modul im VereinOS leisten muss (aus dem Repo)

- Eigener Container, ein Compose-Projekt, gehärtet: rootless, read-only Root-Dateisystem, Speicher- und CPU-Grenze (heutige Module: 64 MB, 0,5 CPU), `egress: false` (kein Internet) (`docs/architektur.md` Abschnitt 4).
- Pflicht-Endpunkte `/vos/health`, `/vos/export`, `/vos/erase`, `/vos/records`; Prüfung des Aufruf-Tokens fertig in `sdk/vosauth` (Go) (`sdk/pflicht-endpunkte.md`).
- Anmeldung nur über den OIDC-Anbieter des Kerns, keine eigenen Passwörter. Fertiger Code-Flow in `sdk/vosauth` – aber nur für Go.
- Die Oberfläche läuft unter `vereinsseite-<zufall>.<kern-host>`. Der Ingress reicht auch anonyme Anfragen durch; ob jemand angemeldet sein muss, entscheidet das Modul (`docs/ingress.md`). Eine schöne Hauptadresse (`verein.example/` für Besucher) gibt es noch nicht: Das ist eine Kern-Änderung (schon in `factory/ideen.md` notiert).
- Grenzen des Ingress: 512 gleichzeitige Anfragen je Modul, keine WebSockets, 10 MiB je Anfrage. Für öffentlichen Verkehr wichtig.
- Daten aus VereinOS: Der **Vereinsname** ist ohne Recht lesbar (`GET /api/v1/module/club`). **Termine** kann ein Modul nur schreiben, nicht lesen („eine API zum Lesen gibt es nicht“, `sdk/calendar.md`). Vorstand ginge über `core.roles.read`, ist aber personenbezogen. Eine Anschrift des Vereins führt der Kern nicht (`sdk/kern-erreichen.md`). Folge: Für Termine, Impressum und Vorstand braucht es neue, kleine Kern-Verträge – unabhängig vom gewählten Werkzeug.
- Lizenz des Projekts: EUPL-1.2. MIT und Apache-2.0 sind unproblematisch; GPL/AGPL in einem eigenen Container ist rechtlich machbar (EUPL nennt GPL als kompatibel), erhöht aber den Prüfaufwand [V].

## 2. Kandidaten

### A) Hugo (Generator) + Decap CMS (Editor) + kleiner Go-Rahmen im Modul
- **Lizenz:** Hugo Apache-2.0 [B, github.com/gohugoio/hugo]. Decap CMS MIT [V, bekannt, LICENSE-Datei nicht abgerufen].
- **Sicherheit/Wartung:** Hugo sehr aktiv (90 000+ Sterne). 2026 viele gemeldete Lücken, fast alle in Teilen, die wir nicht brauchen: Node-Pipeline (PostCSS, Tailwind), Org-Mode, Symlinks; behoben in 0.161–0.166 [B, Debian/Red-Hat-Tracker]. Laut Hugo-Releasenotes liegt der Anstieg an KI-gestützter Suche, nicht an schlechterem Code [B]. Wichtig: Die Lücken betreffen den **Bau**, nicht die Besucher – die sehen nur fertiges HTML. Decap: Releases etwa alle 2–4 Wochen (3.16.0 Ende Aug. bis 3.19.0 am 3. Dez. 2026) [B, GitHub-Releases]; unabhängige Maintainer, finanziert über Sponsoren und das Bezahlangebot „Decap Turbo“ [B, decapcms.org/about, Blog 16.10.2026].
- **Ressourcen:** Hugo ist ein Go-Binary, Bau kleiner Seiten in Millisekunden; Auslieferung statischer Dateien braucht kaum Speicher. 64–128 MB reichen [V].
- **OIDC:** Decap hat keine eigene OIDC-Anmeldung. Aber: Decap kennt das „Proxy-Backend“ (`local_backend`), ein einfaches HTTP-API zum Lesen und Schreiben von Dateien. Der Server dazu (`decap-server`) hat **keine** Anmeldung und ist nur für vertraute Netze gedacht [B, decapcms.org/docs/decap-proxy]. Idee: Wir bauen dieses kleine API selbst in Go nach, hinter der OIDC-Anmeldung des Kerns (`sdk/vosauth`). So bleibt Anmeldung, Rechteprüfung und Speicher bei uns [V – Protokoll vorher genau prüfen; ob Decap `local_backend` auf einer echten Adresse dauerhaft unterstützt, ist offen].
- **Statische Ausgabe:** ja, das ist der Kern von Hugo [B].
- **Themes/Barrierefreiheit:** sehr viele Themes, Qualität schwankt; die meisten laden Google Fonts oder CDN-Skripte [V]. Wir sollten 2–3 eigene, schlichte Themes mitliefern (WCAG 2.2 AA, eigene Schriften) statt fremde.
- **Editor für Laien:** Formulare plus Text-Editor mit Vorschau; kein freier Seitenbaukasten. Für „Start, Neuigkeiten, Seiten, Kontakt“ gut genug [V]. Oberfläche englisch/deutsch über Decap-Übersetzungen [V].
- **DSGVO:** Decap-Oberfläche lädt man sonst von unpkg; wir liefern das Bündel selbst aus [V]. Ausgabe ohne Tracker, wenn die Themes von uns sind.
- **Aufwand als Modul:** mittel. Go-Dienst (Pflicht-Endpunkte, OIDC, Proxy-API, Hugo-Aufruf, Dateiauslieferung), Hugo-Binary im Image, Decap-Bündel. Passt zur Sprache aller anderen Module.
- **VereinOS-Daten:** gut. Das Modul schreibt Vereinsdaten als JSON in Hugos `data/`-Ordner und baut neu. Fehlt nur die Kern-Seite (siehe 1).

### B) Grav (Flat-File-CMS, PHP) mit Admin-Plugin
- **Lizenz:** MIT [V].
- **Sicherheit:** viele Meldungen. Packagist listet 67 Advisories für `getgrav/grav` [B]. 2025: RCE über Plugin-Installation (CVE-2025-50286, CVSS 8.1), Rechteausweitung im Admin, Twig-Sandbox-Ausbruch/SSTI, SSRF; 2026 noch eine Lücke in der Twig-Sandbox für Redakteure (CVE-2026-44738) [B, NVD, Packagist]. Aktuell Version 2.2.45 vom 13.12., fast täglich Releases, mehrere davon zu Twig-Zugriffen [B, GitHub-Releases].
- **Ressourcen:** PHP-FPM + Webserver, 128–256 MB [V].
- **OIDC:** nur über Plugins Dritter [V].
- **Statisch:** nein, jede Besucher-Anfrage läuft durch PHP [V]. Größere Angriffsfläche.
- **Editor/Themes:** gute Admin-Oberfläche, viele Themes [V].
- **Urteil:** guter Editor, aber Sicherheitsbilanz und dynamische Auslieferung widersprechen Leitplanke 2.

### C) Bludit (Flat-File-CMS, PHP)
- **Lizenz:** MIT [V].
- **Sicherheit:** schwach. 2026: kritische RCE über Datei-Upload im API-Plugin mit veröffentlichtem Exploit (CVE-2026-25099), Session-Fixation, mehrere gespeicherte XSS, Path Traversal ohne bekannten Patch (CVE-2026-50869) [B, CERT Polska, NVD, SentinelOne; Versionsangaben widersprechen sich].
- **OIDC:** nein [V]. **Statisch:** nein.
- **Urteil:** ausgeschieden.

### D) Ghost (Node.js)
- **Lizenz:** MIT [V].
- **Ressourcen:** mindestens 1 GB RAM, MySQL 8 nötig; die neue Besucher-Statistik in Ghost 6 braucht Tinybird, selbst betrieben mit sehr hohen Anforderungen (Forum nennt 16 GB) [B, docs.ghost.org/hosting; Zahl zu Tinybird nur aus dem Forum]. Sprengt das Budget (4 GB für Kern + 5 Module).
- **OIDC:** für Redakteure selbst gehostet nicht eingebaut; nur Bastellösungen (Keycloak-Brücke, Proxy-Skripte) [B, forum.ghost.org].
- **DSGVO:** Portal- und Such-Skripte kommen standardmäßig von cdn.jsdelivr.net; umstellbar, aber Handarbeit bei jedem Update [B, Forum, klein.ruhr].
- **Urteil:** stark für Blogs und Newsletter, für uns zu schwer und zu sehr eigene Mitgliederverwaltung (Doppelung zum Kern).

### E) WriteFreely (Go)
- **Lizenz:** AGPL-3.0 [V].
- **Wartung:** aktiv, v0.17.2 am 10.08.2026 [B, blog.writefreely.org].
- **OIDC:** allgemeines OAuth-2.0-Login vorhanden, 2026 RFC-konform nachgebessert [B]. Echte OIDC-Prüfung (ID-Token) nicht belegt.
- **Statisch:** nein. **Themes:** sehr wenige, bewusst minimal. Ein Blog, keine Vereinsseite mit Menü, Kontakt und Impressum [V].
- **Urteil:** schlank, aber falsches Werkzeug.

### F) Publii (Desktop-App, GPL-3.0)
- Gute Themes, sehr laienfreundlich, statische Ausgabe, datenschutzfreundlich [B, getpublii.com]. Aber: Electron-App auf dem eigenen Rechner, kein Server-Editor [B]. Passt nicht zu „alles im Browser“ und nicht zu OIDC. **Ausgeschieden**; gut als Vorbild für Themes und Bedienung.

Am Rand geprüft: **Sveltia CMS** (MIT [V], Nachfolger-Kandidat von Decap, sehr aktiv: v5.7.6 am 14.12.) [B, GitHub-Releases]. Es arbeitet lokal über die File-System-Access-API des Browsers statt über einen Proxy [V]; für einen Server-Editor hinter OIDC deshalb heute schlechter geeignet als Decap. **Zola** (Rust, MIT [V], v0.23.4) wäre statt Hugo möglich; ein langjähriger Nutzer bemängelt die Wartung [B, flufftech.net]. Hugo hat die größere Basis und passt zu Go.

## 3. Vergleich (kurz)

| | Hugo+Decap | Grav | Bludit | Ghost | WriteFreely |
|---|---|---|---|---|---|
| Lizenz | Apache/MIT | MIT | MIT | MIT | AGPL |
| Besucher sehen nur statische Dateien | ja | nein | nein | nein | nein |
| Sicherheitsbilanz für Besucher | gut | mäßig | schlecht | mittel | mittel |
| RAM | ~64–128 MB [V] | ~128–256 MB [V] | klein | ≥1 GB + MySQL | klein |
| OIDC | selbst (Go, sdk) | Plugin | nein | nein | OAuth |
| Editor für Laien | ordentlich | gut | gut | sehr gut | einfach |
| VereinOS-Daten einspielen | einfach (data/) | mittel | schwer | schwer | schwer |

## 4. Empfehlung

**Empfohlen: Hugo als Generator + Decap CMS als Editor, eingebettet in ein kleines Go-Modul.**
Das Go-Modul übernimmt Anmeldung (OIDC über `sdk/vosauth`), Rechte (`vereinsseite.bearbeiten`, `vereinsseite.veroeffentlichen`), das Datei-API für Decap, den Aufruf von Hugo und die Auslieferung der fertigen Dateien. Besucher bekommen nur statisches HTML mit strenger CSP; Hugo läuft nur beim Veröffentlichen. Wir liefern 2–3 eigene, barrierearme Themes ohne fremde Schriften. Vereinsdaten fließen als JSON in `data/`. Das deckt alle Leitplanken in der richtigen Reihenfolge ab und passt in die heutige Modulgröße.

**Ausweichlösung:** Hugo bleibt, aber statt Decap ein **eigener, sehr einfacher Formular-Editor** in React mit `web/ui` (Seiten als Markdown, wenige feste Seitentypen). Das ist mehr Eigenbau, aber ohne fremde Editor-Abhängigkeit und mit unserer i18n und Barrierefreiheit. Lohnt sich, wenn Decap sich hinter dem eigenen Proxy-API als zu wackelig oder zu groß zeigt. Grav nur, wenn ein dynamisches CMS ausdrücklich gewünscht ist – dann mit Admin nur hinter OIDC und Besucher-Auslieferung über Zwischenspeicher.

Erster Schnitt für einen Bau-Job [V]: Modul mit Startseite, Neuigkeiten, freien Seiten, Impressum/Datenschutz als Pflichtfelder im Assistenten, ein Theme, Vereinsname aus dem Kern. Termine und Vorstand erst, wenn der Kern dafür Verträge hat.

## 5. Die drei größten Risiken

1. **Öffentliche Adresse und Last.** Heute heißt die Seite `vereinsseite-<zufall>.<kern-host>` und läuft durch den Ingress des Kerns (512 Anfragen je Modul). Für eine echte Vereinsseite braucht es Kern-Routing der Hauptadresse (oder eigene Domain) und Zwischenspeicher. Ohne diese Kern-Änderung ist das Modul nur halb nützlich, und ein Ansturm trifft den Kern-Prozess mit.
2. **Decap hinter eigenem Proxy-API.** Das Proxy-Backend ist offiziell für die lokale Entwicklung gedacht und hat keine Anmeldung [B]. Wir verlassen uns auf ein Protokoll, das Decap ändern könnte, und müssen Pfade streng prüfen (kein Schreiben außerhalb von `content/`, kein Twig/Template-Upload, Medien auf Typ und Größe prüfen). Außerdem ist Decap groß (React-Bündel) und die Firma dahinter setzt auf das Bezahlangebot Turbo.
3. **Daten aus VereinOS und Pflichtangaben.** Termine sind für Module nicht lesbar, Anschrift des Vereins gibt es im Kern nicht, Vorstand auf einer öffentlichen Seite braucht Einwilligung. Impressum und Datenschutzerklärung unterscheiden sich je Land. Ohne neue Kern-Verträge bleibt die Seite eine Handarbeit – und falsche Pflichtangaben sind ein rechtliches Risiko für den Verein.

## Quellen (abgerufen 2026-12-14)

- Hugo, Lizenz Apache-2.0: https://github.com/gohugoio/hugo
- Hugo-Lücken 2026: https://security-tracker.debian.org/tracker/CVE-2026-44301 , https://security-tracker.debian.org/tracker/CVE-2026-50133 , https://access.redhat.com/security/cve/CVE-2026-75926 , https://bugzilla.redhat.com/show_bug.cgi?id=2537825 , https://security-tracker.debian.org/tracker/CVE-2026-100694
- Decap Releases: https://github.com/decaporg/decap-cms/releases ; Proxy-Backend: https://decapcms.org/docs/decap-proxy/ ; Wartung/Turbo: https://decapcms.org/about/ , https://decapcms.org/blog/
- Sveltia CMS Releases: https://github.com/sveltia/sveltia-cms/releases
- Grav: https://packagist.org/packages/getgrav/grav/advisories , https://nvd.nist.gov/vuln/detail/CVE-2025-50286 , https://github.com/getgrav/grav/releases
- Bludit: https://cert.pl/en/posts/2026/03/CVE-2026-25099/ , https://nvd.nist.gov/vuln/detail/CVE-2026-25100 , https://www.sentinelone.com/vulnerability-database/cve-2026-50869/
- Ghost: https://docs.ghost.org/hosting , https://forum.ghost.org/t/real-world-reports-of-resources-required-to-self-host-tinybird/62088 , https://forum.ghost.org/t/ghost-keycloak-oidc-integration-member-staff/61532 , https://forum.ghost.org/t/is-it-possible-to-disable-jsdelivr-cdn/31761 , https://klein.ruhr/blog/ghost-in-compliance-with-the-gdpr-docker-compose/
- WriteFreely: https://blog.writefreely.org/feed/ , https://blog.writefreely.org/version-0-12
- Publii: https://getpublii.com/ , https://codeberg.org/lunofe/Publii
- Zola: https://github.com/getzola/zola/releases , https://flufftech.net/posts/updated-thoughts-on-zola/
- Im Repo: docs/architektur.md, docs/ingress.md, sdk/pflicht-endpunkte.md, sdk/kern-erreichen.md, sdk/calendar.md, factory/ideen.md
