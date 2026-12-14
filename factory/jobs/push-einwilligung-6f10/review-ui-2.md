# UI-Review Runde 2

Geprüft nur Commit aef78c7 (Snackbar nach „Jetzt nicht“/„Erlauben“, eigener Renew-Titel, Zusatz bei fremden Geräten, 360×640-Probe). Browserprüfungs-Bericht `WT/.cache/browsercheck/20261109T074725Z` gelesen (nicht selbst ausgeführt): `core/mitteilungen` in allen vier Darstellungen grün, die axe-/Ziel-Hinweise sind dieselben wie in den Vorrunden und bereits dokumentiert (Kontrast „ungeprüft“ hinter dem nativen `<dialog>`-Backdrop, Sprungmarke < 48 px).

## Befunde

Keine. Die neue Komponente `PushRenew` (`web/app/src/components/push.tsx`) verwendet ausschließlich M3-Tokens aus `web/ui` (`bg-inverse-surface`, `text-inverse-on-surface`, `text-inverse-primary`, `rounded-extra-small`, `shadow-shadow/30`, `text-body-medium`), keine festen Farbwerte oder Inline-Styles. Der Schließen-Knopf ist ein wiederverwendeter `Button` mit `variant="ghost"`, erfüllt also über `min-h-12` die 48-px-Zielgröße trotz knapper Polsterung (`py-1`). Das Breakpoint-Präfix `medium:` ist im Projekt etabliert (u. a. `navigation.tsx`, `home.tsx`).

Die Liveregion (`aria-live="polite"`, `aria-atomic="true"`, `empty:hidden`) ist dauerhaft im DOM und wird nur über Inhalt sichtbar – entspricht dem Muster der bestehenden Statusmeldung in `PushHint`. Die Snackbar verschwindet nicht automatisch (kein Timeout), was WCAG 2.2.1 entgegenkommt; das ist im `build.md` auch so vermerkt.

Der Dialogtitel wechselt korrekt je Variante (`dialog.title` vs. `dialog.renewTitle`), der native `<dialog>` bleibt per `title`-Prop als zugängliches Label verknüpft; das E2E-Skript sucht den Dialog jetzt konsequent über `renewTitle`. Der Zusatztext `consentElsewhere` erscheint nur bei fremden Geräten (`d.id !== mine`), beim eigenen Gerät nicht – das deckt die neue Zeile im E2E-Ablauf ab.

Die 360×640-Probe im E2E-Ablauf (`boundingBox` innerhalb des Viewports, `scrollIntoViewIfNeeded`, `elementFromPoint`-Prüfung auf Verdeckung) prüft genau das, was in Runde 1 als Hinweis offen war; laut Bericht grün in allen vier Darstellungen.

Übersetzungen (de/en) für `declined`, `consentElsewhere`, `renewTitle` sind kurz genug und folgen demselben Satzbau wie die bestehenden Texte in derselben Datei; kein Hinweis auf Zeilenumbruch-Probleme bei langen Sprachen, da Buttons/Container bereits `flex-wrap`/`whitespace-normal` (`wrapButtonClass`) nutzen.

Urteil: OK
