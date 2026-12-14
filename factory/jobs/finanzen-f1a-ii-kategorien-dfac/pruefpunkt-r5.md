## Prüfpunkt R5 (Mensch hakt vor dem Merge ab; fachliche Annahmen, nicht geprüft)
Spalten: R = Richtung, U = `taxable_turnover` (Umsatz für § 19 UStG, ohne steuerfreie Umsätze nach § 4 Nr. 12, 22), S = `sport_event` (§ 67a AO), Vorlagen Sp/Ku/Fö.
| key | Name | R | Bereich | U | S | Sp | Ku | Fö |
|---|---|---|---|---|---|---|---|---|
| membership_fees | Mitgliedsbeiträge, Aufnahmegebühren | IN | IDEELL | | | x | x | x |
| donations | Spenden | IN | IDEELL | | | x | x | x |
| grants | Zuschüsse (Stadt, Land, Verbände) | IN | IDEELL | | | x | x | |
| interest | Zinsen | IN | VV | | | x | x | x |
| rental_income | Vermietung, Verpachtung | IN | VV | | | x | x | |
| sponsoring_passive | Sponsoring ohne Werbeleistung (Namensnennung) | IN | VV | x | | x | | x |
| advertising | Werbung (Bande, Trikot, Programmheft) | IN | WGB | x | | x | x | |
| sport_admission | Eintritt Sportveranstaltungen | IN | ZB | x | x | x | | |
| entry_fees | Startgelder, Teilnehmergebühren | IN | ZB | | x | x | | |
| course_fees | Sportkurse (auch Nichtmitglieder) | IN | ZB | | x | x | | |
| music_lessons | Unterricht, Kurse | IN | ZB | | | | x | |
| event_admission | Eintritt Konzerte, Aufführungen | IN | ZB | x | | | x | |
| performance_fees | Auftritte bei fremden Veranstaltungen | IN | WGB | x | | | x | |
| bar_sales | Theke, Speisen, Getränke | IN | WGB | x | | x | x | |
| festival_income | Feste, Basare (Eintritt, Verkauf) | IN | WGB | x | | x | x | x |
| trainer_fees | Übungsleiter, Trainer, Dirigent | OUT | IDEELL | | | x | x | |
| equipment | Sportbetrieb bzw. Noten, Instrumente, Geräte | OUT | IDEELL | | | x | x | |
| association_fees | Verbandsbeiträge | OUT | IDEELL | | | x | x | |
| event_costs | Veranstaltungskosten (Saalmiete, GEMA) | OUT | ZB | | | | x | |
| forwarding | Weiterleitung an die geförderte Einrichtung (§ 58 Nr. 1 AO) | OUT | IDEELL | | | | | x |
| projects | Projekte, Anschaffungen für den Förderzweck | OUT | IDEELL | | | | | x |
| purchases | Einkauf Theke und Feste | OUT | WGB | | | x | x | x |
| insurance | Versicherungen | OUT | IDEELL | | | x | x | x |
| bank_fees | Kontoführung, Bankgebühren | OUT | IDEELL | | | x | x | x |
| other_expenses | Verwaltung, Sonstiges | OUT | IDEELL | | | x | x | x |
| cash_difference | Kassendifferenz | BOTH | IDEELL | | | x | x | x |

Summe: Sport 20, Kultur 20, Förderverein 12 Kategorien; Leer 0. Namen auf Englisch legt der Katalog im Code fest.
- [ ] R5-a Vorgabe-Bereiche: Sponsoring passiv VV, Werbung WGB, Eintritt Sport ZB, Theke und Feste WGB, Auftritte WGB, Vermietung VV.
- [ ] R5-b `sport_event` nur für Eintritt, Startgelder und Sportkurse; Speisen, Getränke und Werbung nicht (§ 67a Abs. 1 S. 2 AO).
- [ ] R5-c `taxable_turnover` wie in Spalte U: ohne Beiträge, Spenden, Zuschüsse, Zinsen, Vermietung (§ 4 Nr. 12 UStG) und Teilnehmergebühren und Kurse (§ 4 Nr. 22 UStG). Endgültig prüft R10 in F1d.
- [ ] R5-d Der Bereich bleibt je Position Pflicht, auch unter der Grenze des § 64 Abs. 3 S. 2 AO (E8). Der Vorgabe-Bereich ist nur ein Vorschlag.

