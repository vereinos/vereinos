# Donations

With the module Donations the treasurer records money donations to the club, so that there can be donation receipts later: club data and the notice of the tax office, donors, donations with the mandatory questions and the import of old records. Viewing needs the right **View donations, exemption notices and reports**; entering and importing donors and donations needs **Enter donors and donations**, club data and notices **Set up donations: club data and exemption notices**. The full address of external donors is shown only to those who may **Issue donation receipts**. Issuing, printing and revoking receipts: [Donation receipts](/hilfe/spenden-bestaetigungen). Donations need a network. What a member sees of their own: [My donations](/hilfe/spenden-bestaetigungen#meine-spenden).

## Setup {#einrichtung}

Before the first donation receipt the module needs four things: the [club data](#einstellungen) including the tax number, the answer to the [question on membership fees](#mitgliedsbeitrag), the confirmation of the backup and a valid [notice](#bescheide). Whoever may **Set up donations** finds a wizard for this under **Setup** in the menu (or **Setup wizard** on the settings) that leads through everything step by step; a card under Administration → Modules shows how far it is. **Later** keeps the state, **Not now** hides the card, **Finish** works even if something is missing: the page **Donations** then says what. You can still change everything under **Settings**. While anything is open, the page **Donations** leads to the setup when its list is empty (without the right, to the settings). Entering works anyway.

## Settings {#einstellungen}

Under **Settings** are the **club data** as they appear on the receipts: name and address of the club, the **tax office** without the word "Finanzamt" (e.g. "Chemnitz-Süd"), the **tax number** and who signs. **Role for notes on the notice** is normally left empty: then the module reminds the board (role `vorstand`) before the notice expires; the field shows nothing then, even with `vorstand` stored. If another role is to get the reminder, enter its ID; if there is no such role, the field says so. On the first setup the field **Name of the club** already holds the name from the club settings of VereinOS, if there is one; check it against the tax exemption notice, as receipts print it exactly like this. It is saved only with **Next**. If the saved name later differs from the name in the club settings, a note at the field gives the other name; nothing is changed. The [question on membership fees](#mitgliedsbeitrag) has no answer at first. The switch for the [email to members](/hilfe/spenden-mail) is off at first. **Save** always saves every field.

Below is the box **The backup of VereinOS (with the key file) is set up**. It means the backup of the server with the key file of this VereinOS installation (for the administrators: `core.key`). Tick it only once the administrators confirm that this backup runs: without the key file the copies of the receipts can no longer be read. The tick cannot be taken back; afterwards the page shows the date of the confirmation. If the key of this VereinOS installation is missing or has changed, a note at the top says so: external donors then cannot be entered, changed or shown with their address. If the data were restored from a backup, a note says so; how to confirm the numbers is described under [After a restore](/hilfe/spenden-bestaetigungen#wiederherstellung).

## Question on membership fees {#mitgliedsbeitrag}

"Should the receipts state that the donation is not a membership fee?" – With **Yes** every receipt carries the sentence that the donation is not a membership fee whose deduction is excluded. Clubs need it whose membership fees are not tax-deductible, such as sports, culture and leisure clubs. With **No** the sentence is left out, for instance when the fees are deductible too. If in doubt, ask the tax adviser or the tax office. Without an answer there are no receipts.

## Notices {#bescheide}

Under **Notices** you enter the notice of the tax office that shows the club as tax-privileged: **kind** (exemption notice, annex to the corporation tax notice or assessment under § 60a AO), **tax office**, **date of the notice** (not in the future), **last assessment period** (a year, free for the assessment) and the **purposes**, one per line as it stands after "Förderung" ("des Sports"), at most 20. **Delete** asks first and is meant for entry errors; a notice a receipt rests on cannot be deleted. The **exemption notice** (Freistellungsbescheid) frees the club from corporation tax; the **annex to the corporation tax notice** exists when the club is assessed. New clubs get the **assessment under § 60a AO** before there is an exemption notice. The **last assessment period** stands in the notice at "für die Jahre … bis …": it is the last year. The notice decides until when the club may issue receipts (§ 63(5) AO). If there is no notice, it expires within the next six months or it has expired, a note with the date stands at the top of **Donations** and **Settings**. It goes with a new notice.

## Donors {#spender}

**Donors** lists every donor with kind, name, postcode and place and the number of donations; the search finds names and places. **Members** appear with their name from the club if you may enter donors, otherwise as "Member". Erased members are called "deleted donor"; nothing new is entered for them. **Enter donor** takes a **member** (search by name or number); if it is a donor already, that donor opens. An **external** donor gets a name and, if known, a complete address (street, postcode, place; country DE by default) or none at all. If there are donors with the same name and postcode, the page shows links to them: check whether it is the same person. Externals have **Change**; the street is stored hidden, so you enter the full address again. **Delete** works only without donations. **Show address** (only with the right to issue receipts) first says that viewing is noted in the audit log. Only after **Show** does the page fetch the full address; it stands only in this window and is gone after closing. Lists show postcode and place only.

## Donations {#zuwendungen}

**Donations** shows the donations of a year (money and items) (chosen at the top, eight years back), if you like only those of one donor: day, donor, amount, method, purpose, whether the donation is **receiptable** or why not, cancellations and where it comes from (by hand or import).

**Enter donation** first asks for the **kind of donation**: **money** or **item** (see [Gifts in kind](/hilfe/spenden-sachspende)). For money it asks for the donor (or **Enter new donor**), the **day received** (up to today, at most eight years back), the **amount in euros** (to the cent), the **method** (transfer, direct debit, cash, cash paid in at a bank or other) and a free **purpose**. Then the mandatory questions, without a default:

- "Does the giver receive anything in return (e.g. advertising, logo, banner, admission, goods)?" – "Yes" means sponsoring or a service for payment: no donation receipt, please pass it on to the accounts. Something partly in return counts as "Yes" too.
- Only for members: "Is the payment connected to admission, a levy, a fee or any other payment the club expects?" – "Yes" means: no voluntary donation, no receipt.

The answers cannot be changed later. **Cancel donation** asks for the reason (entry error, paid back, other reason) and adds a cancellation; original and cancellation stay in the list. A correction is a cancellation and a new entry. A donation with a receipt or a simplified proof cannot be cancelled.

## Cash book {#vereinskasse}

- **What for:** If the club also uses the module **Finances**, the cash book does not need money donations typed in a second time. Donations offers it, per day, method and "unrestricted" or "earmarked", the **total and number** of money donations as a booking suggestion, such as "Geldspenden, Überweisung, zweckgebunden, 3 Spenden" (the texts are German: "money donations, transfer, earmarked, 3 donations"). Gifts in kind and waived expenses do not show, as no money moves.
- **What the cash book sees:** Names, donors and the purpose do not go along. But the cash book gets every change of a day total: a day with only one donation shows its amount, and two consecutive states of a day show the amount of a donation entered or cancelled on its own (first 50 €, then 70 €: the second donation was 20 €).
- **Cancellation:** A cancellation for an entry error or another reason changes the day total; **paid back** leaves it and shows as a refund on the day you enter the cancellation.
- **Connecting:** There is nothing to set in Donations. Whoever sets up the finances chooses the source "Donations" and a cut-off day before which everything was booked by hand in the **inbox** of the cash book. This needs a release of VereinOS after 2026.11.14.
- **Restore:** After a restore from the backup, Donations offers suggestions again once the numbers are confirmed [after the restore](/hilfe/spenden-bestaetigungen#wiederherstellung).

## Import {#import}

Under **Import** you take old records from a CSV file (at most 1 MiB, 5,000 rows), in two steps: choose the file and **Show preview**, then take it. The file stays in the window only; the module stores only its checksum. The preview names rows, members, existing and new externals, per row kind, match, day, amount and method, plus errors with row, column and reason, and hints. With errors nothing goes: correct the file and choose it again. If rows have no answer of their own to the mandatory questions, the page asks once **"… for all rows without their own answer"**; the question on obligatory payments only if there are rows of members. **Take** saves everything or nothing. If the file changed since the preview, the page makes a new preview. The same file goes only once.

## Columns of the import file {#import-spalten}

The easiest way is the **template** on the page Import (made-up example rows, please replace them), saved in Excel with "Save as" → "CSV UTF-8 (comma delimited)". The first row names the columns in German or English, in any order and case; separator `;`, `,` or tab; UTF-8 or the encoding of Excel. There is no mapping of your own; the module refuses other columns.

- **Mitgliedsnummer** / `member_number`: set means member; name and address of the row do not count then.
- **Name** / `name`: required for externals.
- **Straße** / `street`, **PLZ** / `postcode`, **Ort** / `city`: all three or none; **Land** / `country` in two letters, empty is DE.
- **Datum** / `date` (required): `DD.MM.YYYY` or `YYYY-MM-DD`, not in the future, at most eight years back.
- **Betrag** / `amount` (required): e.g. `1234.56` or `1,234.56`; `1.234` is ambiguous.
- **Zahlart** / `method` (required): transfer, debit, cash, other or bank deposit.
- **Zweck** / `earmark`: free, up to 100 characters; **Gegenleistung** / `consideration`, **Pflichtzahlung** / `member_obligation`: yes, no or empty; obligatory payment for members only. Cells must not start with `=`, `+`, `-` or `@` (formulas).
