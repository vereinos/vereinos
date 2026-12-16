# Verantwortungsstufen in der Projektführung

## Ziel
Der vom Maintainer am 2026-12-16 freigegebene Wortlaut steht in `docs/projektfuehrung.md` und `docs/architektur.md`.

## Umfang
Genau die unten stehenden Änderungen, wörtlich. Sonst nichts an Inhalt. Wo der bisherige Text durch die neuen Regeln falsch wird (etwa der Punkt „Das darf Claude“, den der Fabrik-Job geändert hat), gilt der neue Wortlaut; den Verweis auf `factory/tools/merge-job` und `land` dort behalten.

## Akzeptanzkriterien
1. Wortlaut wörtlich übernommen, Reihenfolge wie angegeben, Kopfzeile „Stand: 2026-12-16“.
2. `./scripts/check` grün.
3. Keine anderen Dateien geändert.

## Offene Fragen
Keine.

---

# Freigegebener Wortlaut (Maintainer 2026-12-16, mit A bis D; noch nicht im Repo)

## docs/architektur.md, erster Absatz (ein Satz ändert sich)

Alt: „…mit einem Unterschied: Standard- und Community-Module sind **Teil des Projekts**.“

Neu: „…mit einem Unterschied: Die Module des **offiziellen Katalogs** sind **Teil des Projekts**.“

## docs/projektfuehrung.md

Kopfzeile: „Stand: 2026-12-16.“

### NEU vor „Das entscheidet nur der Maintainer“

## Wer verantwortet was

VereinOS hat drei Verantwortungsstufen. Das Ja des Maintainers gilt für die Stufen 1 und 2. Stufe 3 gehört dem Anbieter.

| Stufe | Gegenstand | Entscheidet | Verantwortung |
|---|---|---|---|
| 1. Kern und SDK | Kern (`core/`, `web/app`, `web/ui`, `web/topbar`), Modulvertrag (`sdk/`), Paketierung und Werkzeuge (`packaging/`, `scripts/`, `.github/`, `factory/`), Architektur, Releases, Signatur | Maintainer, immer mit Ja | Maintainer |
| 2. Offizieller Katalog | Module, die das Projekt selbst baut und im offiziellen Katalog führt (heute: beitraege, chat, finanzen, imkerei, spenden) | Maintainer, mit Ja (am Anfang; Aufnahmeregeln folgen) | Maintainer |
| 3. Fremde Module | Module anderer Anbieter mit eigenem signiertem Katalog und eigenem Schlüssel | Anbieter. Kein Ja des Maintainers nötig. | Anbieter. Der Verein entscheidet, wem er vertraut. |

Für Stufe 3 gilt:

- Es gibt keine zentrale Freigabe. Der Maintainer prüft fremde Module nicht und übernimmt für sie keine Gewähr.
- Der Kern schützt trotzdem: Modulvertrag (`vosconform`), Images per Digest, Rückbau auf die vorige Version innerhalb von 7 Tagen.
- Der Verein bleibt für die Daten seiner Mitglieder verantwortlich (DSGVO). Der Anbieter ist meist sein Auftragsverarbeiter. Ab 2026.12.6 weist die Oberfläche beim Eintragen eines Anbieters darauf hin.
- Fremde Module nennen sich nicht „offiziell“ und führen das Zeichen VereinOS nicht als Herkunftsangabe.
- Anbieter schützen ihren Katalogschlüssel (offline, mit getrenntem Ersatzschlüssel). Wer ihn verliert, kann schädliche Updates an alle seine Vereine ausliefern. Das steht in der Anleitung „Module anbieten“.

### „Das entscheidet nur der Maintainer“

Einleitung, neuer Satz am Ende: „Das gilt für Kern, SDK und den offiziellen Katalog (Stufen 1 und 2). Für Module anderer Anbieter (Stufe 3) entscheidet der Anbieter selbst.“

Geänderte Punkte:

- Modul-Images des **offiziellen Katalogs** veröffentlichen (erst nach ausdrücklichem Ja).
- Entscheidungen über die **Ausrichtung** (Zyklus, Zielgruppe, Ton nach außen, neue Module im offiziellen Katalog, Marke).
- NEU: Änderungen am Modulvertrag (`sdk/`), an `docs/architektur.md`, `LICENSE`, `SECURITY.md` und `.claude/`.

### „Das darf Claude ohne Rückfrage“, zweiter Punkt

Änderungen gehen für alle gleich als **Pull Request** nach `main`, auch die des Maintainers und der Fabrik. Claude legt den Pull Request an und merged ihn nach grünen Prüfungen (Wartezeit und Freigaben nach den Regeln des Repos). Kein direkter Push auf `main`, kein `--force`. Was unter „Das entscheidet nur der Maintainer“ steht, merged Claude erst nach dessen Ja.

### „Feste Regeln“

Punkt „Community Store“ neu: **Community Store:** keine zentrale Freigabe von Anbietern (Stufe 3, siehe „Wer verantwortet was“). Die Administration trägt Anbieter selbst im Browser ein und trägt damit die Entscheidung. Gegen fehlerhafte Module schützt der Rückbau auf die vorige Version.

Punkt „Halbjahres-Zyklus“, neuer Satz am Ende (aus dem freigegebenen Plan): Einmalige Ausnahme: `2026.12.6` mit den Änderungen, die später schwer durchzusetzen wären (Entscheidung vom 2026-12-16).

NEU:

- **Drei Stränge:** Kern (`core/`, `web/app`; Halbjahres-Zyklus), SDK (`sdk/`; Verträge nur additiv, eigene Versionierung) und Module (`modules/<id>`; jederzeit). Jeder Strang bekommt nach und nach eigenes Backlog, eigene Labels, eigene Dokumentation.
- **SDK-Versionierung:** Das SDK ist ein eigenes Go-Modul (`vereinos.org/vereinos/sdk`) und wird getrennt vom Kern getaggt: `sdk/v1.JJJJMM.N`. Der erste Tag `sdk/v1.202612.0` kommt, wenn Modulvertrag und Katalogformat fertig sind. Die Nummer folgt der Kalenderlogik des Kerns und bleibt für Go gültig. Ein Vertragsbruch ist eine neue Hauptversion mit neuem Pfad (`…/sdk/v2`); die alte Hauptversion bleibt mindestens zwei Halbjahres-Releases gültig. Verträge werden sonst nur additiv erweitert.

