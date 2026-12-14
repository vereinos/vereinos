## Runde 1
Status: FERTIG (letzter Gesamtlauf von ./scripts/browsercheck nach den letzten Änderungen steht noch aus, siehe Hinweise)
Commits: a65ba10b finanzen: reserves page with create, moves, reversal and print (F6-ii)
Geändert:
- web/finanzen/src/pages/reserves.tsx – neue Seite /reserves (Jahr, fester Satz, Hinweise, Karten je Rücklage, Bewegungen als Karten bzw. ab 1280 px Tabelle, Summen, Endbestände, Drucken)
- web/finanzen/src/components/reserve-{create,move,reverse}-dialog.tsx – Dialoge Anlegen, Zuführung/Auflösung, Gegeneintrag
- web/finanzen/src/lib/reserves.ts – Grenzen, Jahreswahl, Prüfungen vor dem Senden, Hinweis-Schlüssel
- types.ts, lib/api.ts, api/hooks.ts (useReserves, gcTime 0), lib/help.ts (RESERVES_HELP), lib/nav.ts (also /reserves), lib/errors.ts (3 neue Codes, Kontext reserve), app.tsx (Route hinter NotForSubCash), pages/overview.tsx (Knopf „Rücklagen {Jahr}“ nach Haushaltsplan)
- locales de/en – Block reserves, overview.reserves, error.code.* (angehängt)
- index.css – Druckregeln (hell auf Papier) für data-print-reserves, angehängt
- vite.config.ts – docs/hilfe in server.fs.allow, damit der Vitest die Anker der Hilfeseiten lesen kann
- test/fake-server.ts – Rücklagen-Routen wie store/reserves.go; reserves.test.tsx (27 Tests, AK 1–11); sub-cash.test.tsx um /reserves erweitert
- docs/hilfe/{de,en}/finanzen-ruecklagen.md (50 Zeilen, Anker anlegen, beschluss, gegeneintrag, hinweise, drucken), hilfe_test.go; finanzen.md und finanzen-haushalt.md haben schon 60 Zeilen, daher kein Verweis dort
- docs/finanzen-verfahren.md Abschnitt 15 „Oberfläche“ + Änderungsverzeichnis; module.json 2026.11.48; README (Stand, Seite /reserves)
- web/e2e/flows/finanzen/ruecklagen.spec.ts (neu), teilkasse-lesen.spec.ts (Lea liest Rücklagen ohne Knöpfe), teilkasse.spec.ts (Kai: /reserves kein Zugriff)
Prüfungen: ./scripts/check – grün („✓ all checks passed“, „# skipped 0“) vor den letzten Änderungen (Beschriftung der Knöpfe, Druck-CSS, E2E-Druckprüfung); danach tsc und Vitest der betroffenen Dateien grün. ./scripts/browsercheck --module finanzen: Gesamtlauf .cache/browsercheck/20261130T103242Z Exit 1 nur wegen ruecklagen (route.fetch); nach Korrektur --flow finanzen/ruecklagen Exit 0 (.cache/browsercheck/20261130T103850Z, 4/4 grün). Ein weiterer Gesamtlauf lief beim Abschluss noch.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Keine Backend-Änderung; nichts fehlte im Backend.
- Nach 409 schließt der Dialog, die Liste lädt neu, der Text steht auf der Seite (wie Haushaltsplan).
- Auflösung vor dem Senden auf höchstens Stand 31.12. des Jahres geprüft.
- Leerzustand im E2E per page.route mit geleerter echter Antwort fotografiert (gemeinsame Datenbank der vier Projekte).
- Vor dem Merge bitte ./scripts/check und ./scripts/browsercheck --module finanzen noch einmal vollständig laufen lassen (Druckansicht im dunklen Projekt ist nach der CSS-Ergänzung neu zu prüfen).

## Abschluss Runde 1
Status: Merge und ./scripts/check fertig, voller Browserlauf auf dem Endstand bei Übergabe noch nicht beendet
Commits: a65ba10b finanzen: reserves page with create, moves, reversal and print (F6-ii); 72eedb95 Merge branch 'main' into factory/finanzen-f6-ii-ruecklagen-ui-843f
Merge mit main (F4d-i, 2026.11.47): Konflikte in module.json (bleibt 2026.11.48), docs/finanzen-verfahren.md (Absatz „Oberfläche“ bleibt in Abschnitt 15, danach Abschnitt 16 Vier-Augen; Änderungsverzeichnis 46 → 47 → 48) und README (Stand 2026.11.48 mit F6-ii, dann F4d-i). Die Locales (FOUR_EYES_ON/OFF) hat Git ohne Konflikt zusammengeführt.
Prüfungen auf 72eedb95: ./scripts/check grün („✓ all checks passed“, „# skipped 0“, finanzen 947 Vitest-Tests). ./scripts/browsercheck --module finanzen lief bei Übergabe noch (Bau der Images); Ergebnis offen.
Roter erster Lauf (20261130T103242Z): `route.fetch` stellt die Anfrage aus dem Node-Prozess des Runners. Den Namen `finanzen-test2345.localhost` löst nur Chromium selbst auf Loopback auf. Im internen Docker-Netz ohne DNS scheiterte der Runner deshalb mit `getaddrinfo EAI_AGAIN`. Behoben: Die Seite liest die echte Liste selbst (`page.evaluate`, Body ganz gelesen), die Route liefert sie geleert aus, ohne `route.fetch`. Danach war der volle Lauf 20261130T103939Z (Stand nach dem Beschriftungs-Fix, vor der Druck-CSS) Exit 0 mit `finanzen/ruecklagen` in allen vier Projekten grün.
Druck dunkles Projekt: Das Foto 20261130T103850Z/…/desktop-dunkel/…/06-rucklagen-druckansicht.png war dunkel. Behoben mit Druckregeln für `data-print-reserves` in index.css (wie Haushaltsplan); der E2E-Ablauf prüft jetzt hell/weiß/schwarz und Überlauf 0 im Druck. Ein frisches Foto dazu liefert erst der laufende Gesamtlauf; noch nicht angesehen.
Offen für den Koordinator: Ergebnis des laufenden ./scripts/browsercheck --module finanzen (Log scratchpad bc5.log, Ordner in .cache/browsercheck/ mit Zeit nach 11:50 UTC) abwarten und die Fotos Leerzustand, Dialog Zuführung, Gegeneintrag und Druckansicht bei mobile-hell, mobile-dunkel und desktop ansehen.

Nachtrag Abschluss Runde 1: Der volle ./scripts/browsercheck --module finanzen auf 72eedb95 ist fertig, Exit 0, 88/88 Abläufe × Projekte grün, Tests: 179 bestanden, Ordner .cache/browsercheck/20261130T104600Z (Dauer 371 s). Angesehen in screenshots/finanzen/ruecklagen/<projekt>/rucklagen/:
- Druckansicht desktop-dunkel und mobile-dunkel (06-rucklagen-druckansicht.png): hell, schwarz auf weiß, keine Knöpfe, kein Überlauf.
- Leerzustand mobile-hell (01): in Ordnung.
- Dialog Zuführung desktop-hell (02): in Ordnung.
- Gegeneintrag mobile-dunkel (04): in Ordnung.
