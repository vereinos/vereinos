# Membership fees

With the module Membership fees the treasurer keeps the fees of the club: which fees apply, who has a reduction, who pays for whom and what each member owes per period. Viewing needs the right **View fees and reports**; changing and running the charges need **Manage fee rates, reductions and payers**. Membership fees need a network. Mandates and collections by direct debit are explained on the page [Direct debit: mandates and collections](/hilfe/beitraege-einzug).

## Setup {#einrichtung}

Under **Setup** in the menu (right **Set up membership fees**) you set up the module in five steps; that is also where you change the settings later. (1) **Settings:** how much someone pays who joins during a period, the **lead time** of the direct debit in bank business days (1 to 10, ask your bank) and the **notice** before collection (1 to 60 days, 14 are usual, fewer only if the statutes, the fee rules or the mandate say so); the defaults suit most clubs. (2) **Check fee rates:** where a fee type has no [fee rate](#saetze), the charge run creates nothing for it. (3) **Creditor:** name and address of the club as they should appear on the mandate form, the **creditor identifier** and the IBAN of the club account; without a creditor identifier leave the fields empty. Once saved the page shows the account only masked; with **Change** you enter everything again. (4) **Mandate reference:** the **short name** (A to Z and digits, 1 to 10 characters) every mandate reference starts with (TSV-1, TSV-2 …); with a saved creditor the page suggests one from the name of the club. (5) **Summary:** what is done and what is missing, with **Go to step**.

**Name from the club settings:** On the first setup the name field already holds the name from the club settings of VereinOS if it fits direct debit files unchanged: at most 70 characters, where umlauts count twice (ä becomes ae), and no characters these files do not know, such as ★. You can change it; the club settings stay as they are. The creditor is saved only with **Next**, and only once address, creditor identifier and IBAN are entered too. If you leave them empty, **Next** skips the step and does not save the name either. If the saved name later differs from it, a note gives the name from the club settings; that need not be a mistake. If it fits direct debit files, **Use this name** opens the form with it; enter the IBAN there again, nothing is saved before **Next**. If it does not fit, the note says why; you enter a different name with **Change**.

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

**Cancel charge** adds a cancellation with the opposite amount; both stay in the history. A cancellation cannot be cancelled, and a cancelled charge not a second time. What was paid on the charge becomes credit. **Correct** is only offered on the latest revision that is not cancelled. You enter the new amount (from €0.00) and, if needed, a new due day from 1 January 2000 to two years after the end of the period. This creates a cancellation of the old and a new charge with the new amount, without reduction; payments so far still count. Both ask once more first. If someone else cancelled or corrected the charge meanwhile, the dialog says so and the history reloads. If a member was deleted in the club, their charges can still be paid, cancelled, offset and refunded so the books can be settled, but no longer corrected.

## Credit {#guthaben}

If more was paid than owed, for example after a cancellation, the balance is negative: a **credit**. **Offset** books credit to an open charge of the same member, such as the fee of the next year; the amount is filled in with the smaller of credit and open amount, and an offset is always dated today. **Refund** pays credit out, at most as much as there is, with the day of the payout (from 1 January 2000 to one year after today). If everything is cancelled, the module books the credit on the latest revision that is no cancellation. Offsets and refunds cannot be changed afterwards either.

## Fee rates {#saetze}

Under **Rates** you find the fee types of the club by department, each with the rate of today and its history. The club creates the fee types themselves with its departments. With **Create rate** you enter the **amount in euros** for the whole period, at most to the cent (12.50); the **rhythm** (yearly, half-yearly, quarterly or monthly); **applies from**, the month from whose first day the rate applies; and **due after days**, how many days after the start of the period the fee is due. A fee type has only one rate from a given month. You enter a raise as a new rate from the month it applies; the old one stays in the history.

## Reductions {#ermaessigungen}

Under **Reductions** you create the kinds, such as “Pupils 50 %” or “Family discount €10.00”, with or without **Proof needed**. A kind a member has can be deleted only once you removed the assignments. “Proof needed” cannot be switched off while a member has a proof check date for it.

With **Assign reduction** you find the member by name or number and enter from when to when the reduction applies (empty: without end) and when you checked the proof. The module never stores the proof itself. A member has at most one reduction at a time; if two overlap, the dialog says so.

## Payers {#zahler}

Under **Payers** every member is listed with who pays the fee and how: by **bank transfer** or **direct debit**. With **Edit** you choose “pays themselves” or another member, for example a parent for the children. There are no chains: whoever pays for others has no payer. **Remove entry** deletes the row; the preview of the charge run then points to the member without a payer.

## Roles and the menu Finances {#rollen}

Membership fees suggests four roles ([Roles](/hilfe/rollen)). **Treasurer** has all four rights; **View membership fees**, **Auditor** and **Board** only **View fees and reports**. A suggestion only applies once the administration takes it over under **Administration → Roles**; a new role then applies to the people it is assigned to. **If Auditor or Board already exists**, for example from the [club treasury](/hilfe/finanzen), taking over extends that role: everyone who already holds it gets the right at once, without a new assignment. With the right you see everything the pages show: names and member numbers, charges, payments, open items and history per member, payers, reductions per member with type, period and the date the proof was checked (never the proof itself; the type alone, such as “social rate”, can hint at someone’s social situation or health), mandates with account holder, reference and masked IBAN (DE89 •••• 1234), pre-notifications, collections with their items and the reason of a returned debit (such as insufficient funds), the audit, the report per department and the creditor details of the club (IBAN masked). You can take along the report per department as CSV and printout and the audit as CSV with account ID and mandate reference. The full IBAN, the mandate form, the report for the account holder, the list of pre-notifications, the debit file and every change stay closed. The audit of the accounts needs this (samples of charges and payments, returned debits, mandate changes); the board is responsible for the data and decides on reminders and expulsion. If you do not want to show names to auditors, do not take over the suggestion.

Membership fees belongs to the menu **Finances** with the cash book and donations: the app grid has one tile **Finances**, the menu shows the pages of the group first, among them **Fees** (the charges), then Collection and the other pages, on phones from the fifth destination on under **More**.
