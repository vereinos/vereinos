# Membership fees

With the module Membership fees the treasurer keeps the fees of the club: which fees apply, who has a reduction, who pays for whom and what each member owes per period. Viewing needs the right **View fees and reports**; changing and running the charges need **Manage fee rates, reductions and payers**. Membership fees need a network.

## Setup {#einrichtung}

Under **Setup** in the menu (right **Set up membership fees**) you set up the module in five steps; that is also where you change the settings later. (1) **Settings:** how much someone pays who joins during a period, the **lead time** of the direct debit in bank business days (1 to 10, ask your bank) and the **notice** before collection (1 to 60 days, 14 are usual, fewer only if the statutes, the fee rules or the mandate say so); the defaults suit most clubs. (2) **Check fee rates:** where a fee type has no [fee rate](#saetze), the charge run creates nothing for it. (3) **Creditor:** name and address of the club as they should appear on the mandate form, the **creditor identifier** and the IBAN of the club account; without a creditor identifier leave the fields empty. Once saved the page shows the account only masked; with **Change** you enter everything again. (4) **Mandate reference:** the **short name** (A to Z and digits, 1 to 10 characters) every mandate reference starts with (TSV-1, TSV-2 …); with a saved creditor the page suggests one from the name of the club. (5) **Summary:** what is done and what is missing, with **Go to step**.

**Applying for a creditor identifier:** In Germany the Deutsche Bundesbank issues it free of charge through its online procedure; search the web for “Gläubiger-Identifikationsnummer Bundesbank beantragen”. You need the name and address of the club, the number in the register of associations and a contact person; the number comes by post or e-mail. **Choose the short name with care:** it appears on every mandate form and on the bank statements of the payers. Once saved it cannot be removed, only changed; mandates already created keep their number.

**Next** saves the step. **Later** keeps the setup for later, **Not now** hides it; both drop what is not saved yet in the current step. **Finish** completes it, even with steps open, and names what is missing. The list of charges and bank transfers work anyway, **direct debits only with creditor and short name**. You can continue at any time under **Setup** or under Administration → Modules.

## Charge run {#sollstellung}

The **Charges** list shows per member, fee type and period what is owed (**Due**), what is paid (**Paid**) and the **Balance**. Choose the period at the top (year, half year, quarter or month) and, if you like, department, fee type and status. A year shows its quarters and months too. **Load more** brings further rows. A member the club has deleted shows as “deleted member”.

With **Charge run** you create the fees of a period, in two steps:

1. Choose the period and **Show preview**. The preview names the number of charges, the total, the totals per department and notes with names: fee type without a rate, member without a payer, proof of a reduction missing or older than 12 months, deleted member skipped.
2. **Create …** asks once more (“Create the charges for 2027: 412 charges, €24,680.00”). Only **Create** in the dialog creates the charges.

If something changed since the preview, such as a rate or a membership, the module creates nothing and shows the new preview. Check it and confirm again. A second run for the same period creates only what is missing; a new rate does not change charges already created. Created charges cannot be deleted, only cancelled or corrected (see [Cancellation and correction](#storno)).

## Payments {#zahlungen}

A click on a name in the list of charges opens the **charge**: at the top member, fee type, department and period, below that due, paid, balance and due day, then the **history** with every version of the charge (revision), every cancellation and every payment. A reduction shows on the charge as it applied at the charge run: base amount, reduction, amount. With the filter **Member** the list shows only the charges of one member, with **Status** only open charges or only credit.

With **Record payment** (on the page of the charge or right in the row of the list, only while something is open) you enter what came in: the **amount in euros** (filled in with the open amount, from €0.01 to €100,000.00), the day it was **paid on** (filled in with today, from 1 January 2000 to one year after today; a day in the future gets a question of its own), the **method** (transfer, cash or other) and, if you like, a **note** of at most 200 characters, such as “cash box summer party”. Please do not enter health or social data in the note, nor reasons for a reduction.

Before saving, the dialog sums everything up (“Record a payment of €30.00 in cash on 12 Nov 2026 for Erika Example, basic fee 2026?”). **Payments and charges are records:** they can be neither changed nor deleted afterwards, only balanced by a counter booking (cancellation, offset, refund). This keeps what was booked when traceable for the audit, and the retention period of eight years after the end of the year applies to every record.

## Cancellation and correction {#storno}

**Cancel charge** adds a cancellation with the opposite amount; both stay in the history. A cancellation cannot be cancelled, and a cancelled charge not a second time. What was paid on the charge becomes credit.

**Correct** is only offered on the latest revision that is not cancelled. You enter the new amount (from €0.00) and, if needed, a new due day from 1 January 2000 to two years after the end of the period. This creates a cancellation of the old and a new charge with the new amount, without reduction; payments so far still count. Both ask once more first.

If someone else cancelled or corrected the charge meanwhile, the dialog says so and the history reloads. If a member was deleted in the club, their charges can still be paid, cancelled, offset and refunded so the books can be settled, but no longer corrected.

## Credit {#guthaben}

If more was paid than owed, for example after a cancellation, the balance is negative: a **credit**. **Offset** books credit to an open charge of the same member, such as the fee of the next year; the amount is filled in with the smaller of credit and open amount, and an offset is always dated today. **Refund** pays credit out, at most as much as there is, with the day of the payout (from 1 January 2000 to one year after today).

If everything is cancelled, the module books the credit on the latest revision that is no cancellation. Offsets and refunds cannot be changed afterwards either.

## Fee rates {#saetze}

Under **Rates** you find the fee types of the club by department, each with the rate of today and its history. The club creates the fee types themselves with its departments. With **Create rate** you enter the **amount in euros** for the whole period, at most to the cent (12.50); the **rhythm** (yearly, half-yearly, quarterly or monthly); **applies from**, the month from whose first day the rate applies; and **due after days**, how many days after the start of the period the fee is due.

A fee type has only one rate from a given month. You enter a raise as a new rate from the month it applies; the old one stays in the history.

## Reductions {#ermaessigungen}

Under **Reductions** you create the kinds, such as “Pupils 50 %” or “Family discount €10.00”, with or without **Proof needed**. A kind a member has can be deleted only once you removed the assignments. “Proof needed” cannot be switched off while a member has a proof check date for it.

With **Assign reduction** you find the member by name or number and enter from when to when the reduction applies (empty: without end) and when you checked the proof. The module never stores the proof itself. A member has at most one reduction at a time; if two overlap, the dialog says so.

## Payers {#zahler}

Under **Payers** every member is listed with who pays the fee and how: by **bank transfer** or **direct debit**. With **Edit** you choose “pays themselves” or another member, for example a parent for the children. There are no chains: whoever pays for others has no payer. **Remove entry** deletes the row; the preview of the charge run then points to the member without a payer.

## Mandates {#mandate}

A direct debit needs a signed **SEPA mandate** of the account holder. Under **Mandates** in the menu you see every active mandate (with **Show** the ended ones too): reference, account holder, the IBAN masked only, status, day of signature, how long it stays valid without a collection (36 months after the last collection) and for how many members it pays. Everyone who may view fees may look; creating, changing, printing and seeing the full IBAN need **Handle direct debits and mandates**.

**Create mandate:** choose whether the account holder is a member or not (a parent, say), enter the name as on the account (at most 70 characters), the **IBAN** (spaces do not matter, the page checks the check digits), the day of the **signature** (not in the future) and the 1 to 20 members the mandate pays for. If the IBAN is on another mandate already, the page names its reference; only **Create anyway** creates a second one. Without the **prefix of the mandate references** (see [Setup](#einrichtung)) no mandate can be created.

The page of a mandate lists its payers by name and the **pre-notifications**. **Change**, **Change payers** and **Revoke** ask with a summary first.

- **Print form** opens the mandate form with the announced due days in a new window, **Report for the account holder** shows what the module keeps about the account holder; both in German or English and with the full IBAN. Allow pop-ups for the page. Without creditor details there is no form; the page then links the step of the setup.
- **Show IBAN** shows the full IBAN only after a question, only in the dialog, and every call is logged with your account.
- **Change** takes a new name or a new IBAN; the bank learns the change with the next collection.
- **Change payers** sets whom the mandate pays for; without a member it ends.
- **Revoke** records the day the account holder revoked (between signature and today). An ended mandate cannot be taken up again.

## Collection {#einzug}

Under **Collection** you find the direct debit runs with collection day, state, number of debits, total and the masked club account. **New collection** works like the charge run, in two steps:

1. **Preview:** the earliest possible collection day is preset (lead time from the setup, bank business days only); you may choose a later day up to one year after today. The preview shows count and total, the club account, the debits per mandate and the skipped charges with name and reason: no payer, direct debit without a mandate, mandate ended or expired, part of another collection already, covered by credit, or the collection is full.
2. **Create collection …** asks once more (“Create collection for 1 Dec 2026: 12 direct debits, €1,440.00”). The charges are then part of the collection and cannot be cancelled or corrected until it is discarded.

If the creditor details changed since the last collection, the preview shows the new account; tick **Creditor change checked** only after checking it. On the page of a collection, **Download file** saves the file for the bank (`lastschrift-<day>.xml`, with full IBANs, the download is logged). Upload it in online banking and delete it afterwards. Beside the collection stands the start of the **checksum**: compare it with the upload confirmation of your bank. Then note **Submitted to the bank**; there is no file afterwards. **Discard** frees the charges again; do not upload a downloaded file then. If the page says the file changed (a mandate or the creditor was changed), discard the collection and create a new one.

**After a restore** from a backup, collections wait: a banner names the time of the data. Check on the bank statement which direct debits ran since then and confirm this with the tick box; only then new collections, files and notes work again.
