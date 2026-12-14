# Code-Review Runde 1
Prüfungen: ./scripts/check – grün

## Befunde
1. [niedrig] core/internal/records/records.go (`helpers.recipients`, En) – Die Spec sagt „En bleibt“, der Build ändert genau einen englischen Satz („role admin“ → „administration role“). Das ist begründet, weil der neue Test auch En prüft und die Stelle Rechtevergabe ist. Der Inhalt bleibt gleich → so lassen, in der Spec-Abweichung vermerkt.
2. [niedrig] core/internal/i18n/locales/en.json – Drei Texte „administrators“ → „administration“ gehen über die Spec hinaus („en nur, wo eine Regel greift“). Die Regel „admin“ greift hier, also vertretbar. Die Goldendateien (ingress, oidc) sind nur deswegen neu und passen dazu → kein Handlungsbedarf.
3. [niedrig] core/internal/vocabulary/vocabulary.go – Die Regeln liegen jetzt in drei Kopien: web/app (TS), docs/hilfe (Go) und core/internal/vocabulary. `docs/hilfe` kann das Paket wegen `internal` nicht importieren, und TS ohnehin nicht. Das Paket vermeidet zwei weitere Kopien (i18n und records teilen es). Es ist klein, hat einen Tabellentest, und der Kommentar nennt die Gegenstücke. Vertretbar → keine Änderung. Ein Hinweis in `docs/hilfe/vocabulary_test.go` auf das dritte Gegenstück wäre nett, ist aber nicht nötig.
4. [niedrig] core/internal/records/vocabulary_test.go – Der Reflection-Durchlauf hat einen eigenen Test (`TestTextsOfTheRegister`), und `len(de) < 200` fängt einen leeren Durchlauf. Das ist gut, nichts zu tun.

## Prüfung gegen die Spec
- Akzeptanz 1: `./scripts/check` grün (selbst gelaufen).
- Akzeptanz 2 und 3: Die Goldendateien von invitemail und dataexport zeigen „Zugang“, „Kein Zugang – …“ und „Funktionen mit Geltungsbereich“. Die festen Texte in `sections_test.go`, `export_test.go` und `dataexport_wiring_test.go` sind nachgezogen. Goldene Dateien ändern sich nur durch Textänderung (ropa, ingress und oidc folgen aus records.go und en.json).
- Akzeptanz 4: `Problems` meldet verbotene Wörter, Ausnahmen ohne Grund und veraltete Ausnahmen. Der Tabellentest der Prüffunktion ist vorhanden. Die Gegenprobe mit „dein Konto und die Rolle“ ist im Build dokumentiert.
- Akzeptanz 5: Der Records-Test ist grün. „Vorstand“ steht nur in den vier benannten Ausnahmen (Postfach, § 26 BGB), jeweils mit Grund.
- Akzeptanz 6: „Zugang und Sicherheit“ in topbar de, der Test ist angepasst, und der web/app-Vokabeltest läuft über web/topbar mit eigener Mindestzahl (20). Die Grenze 1000 gilt nur für web/app.
- Akzeptanz 7: `git diff --stat main...HEAD -- modules` ist leer, und unter `web/` ändern sich nur app und topbar.
- Aussagegleichheit in records.go: Aus den Stichproben der Umformulierungen „das Konto“ → „die Person“ (Handlungen) ergibt sich keine Verschiebung bei Frist oder Empfänger. Fristen bleiben am Zugang („längstens mit dem Zugang“).
- Stabilität und Ressourcen: Es gibt nur Texte und Tests, keine Laufzeitpfade. Die einzige Codeänderung im Produkt ist der Text in `recover.go`.
- Einfachheit: keine neue Abhängigkeit, kein toter Code. `Exceptions.cover` ist klein und sortiert deterministisch.

Urteil: OK
