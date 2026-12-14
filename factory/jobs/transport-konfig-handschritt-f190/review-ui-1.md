# UI-Review Runde 1

## Befunde
1. [niedrig] `web/app/src/components/transport-config.tsx:89` – Der Link „So ändert man die Konfiguration“ (und der bereits bestehende „Hilfe zum Transport“) bleibt mit ~17 px Höhe unter 48 px (Browsercheck-Hinweis, mobil). Kein axe-Befund, nur ein Hinweis, und das Muster entspricht bereits vorhandenen Hilfe-Links im selben Bildschirm → optional bei Gelegenheit, nicht blockierend für diesen Job.

Material 3: Warnung (`bg-error-container`/`text-on-error-container`), Codeblock (`bg-surface-container-low`) und Knopf (`variant="outline"`) nutzen ausschließlich Tokens aus `web/ui`, keine festen Farbwerte. Komponente `Button` wiederverwendet statt neu gebaut.

Responsiv: Bei 360 px (Browsercheck-Screenshots mobil-hell/mobil-dunkel) brechen lange Befehle im `<pre>` per `whitespace-pre-wrap`/`break-all`, keine horizontale Seitenrolle; der Kopier-Knopf („Befehle kopieren“, mit sichtbarem Text und zusätzlichem `aria-label` je Schlüssel) ist ausreichend groß. Desktop nutzt den vorhandenen Abschnitts-Rhythmus der Seite.

Hell/Dunkel: Beide Themen in den Screenshots geprüft, Kontrast der Warnung (rot auf hellem/dunklem Grund) wirkt ausreichend, Browsercheck meldet keinen axe-Befund in keinem der vier Durchläufe (Exit 0, 4/4 grün).

Barrierefreiheit: Liste hat `aria-labelledby` auf die Überschrift „Konfiguration (von Hand)“; Warnung hat eigene `id`, mit der der Kopier-Knopf per `aria-describedby` verknüpft ist; die Warnung kombiniert Icon (`TriangleAlert`) und Text, nicht nur Farbe; Rückmeldung nach dem Kopieren läuft über eine immer gerenderte `role="status"`-Live-Region (inkl. Fehlerfall `copyFailed`), die per `key`-Wechsel erneut vorgelesen wird – gute Lösung für das bekannte Problem „Live-Region + Text gleichzeitig eingefügt wird oft nicht angesagt“. `config_by_hand` zeigt laut Code (`releasable = refusalOf(plan) === ''`) und Tests weder „Weiter“ noch „Transport starten“, dafür den Hilfe-Link.

PWA: Keine externen Schriften/CDNs, Icons aus `lucide-react` (bereits im Projekt), Zwischenablage-Zugriff mit Fallback-Text bei Fehler (z. B. offline/kein Berechtigungszugriff).

Sprachen: Texte unter `transport.config.*` vollständig in de und en vorhanden; Schlüsselnamen in `<code>` mit `font-mono`, lange Übersetzungen (z. B. „Aufbewahrungsfrist der Mitglieder in Jahren“) brechen laut Screenshot bei 360 px sauber um.

Urteil: OK
