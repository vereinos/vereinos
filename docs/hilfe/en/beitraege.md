# Membership fees

With the module Membership fees the treasurer keeps the fees of the club: which fees apply, who has a reduction, who pays for whom and what each member owes per period. Viewing needs the right **View fees and reports**; changing and running the charges need **Manage fee rates, reductions and payers**. Membership fees need a network.

## Charge run {#sollstellung}

The **Charges** list shows per member, fee type and period what is owed (**Due**), what is paid (**Paid**) and the **Balance**. Choose the period at the top (year, half year, quarter or month) and, if you like, department, fee type and status. A year shows its quarters and months too. **Load more** brings further rows. A member the club has deleted shows as “deleted member”.

With **Charge run** you create the fees of a period, in two steps:

1. Choose the period and **Show preview**. The preview names the number of charges, the total, the totals per department and notes with names: fee type without a rate, member without a payer, proof of a reduction missing or older than 12 months, deleted member skipped.
2. **Create …** asks once more (“Create the charges for 2027: 412 charges, €24,680.00”). Only **Create** in the dialog creates the charges.

If something changed since the preview, such as a rate or a membership, the module creates nothing and shows the new preview. Check it and confirm again. A second run for the same period creates only what is missing; a new rate does not change charges already created. Created charges cannot be deleted, only cancelled.

## Fee rates {#saetze}

Under **Rates** you find the fee types of the club by department, each with the rate of today and its history. The club creates the fee types themselves with its departments. With **Create rate** you enter:

- **Amount in euros** for the whole period, at most to the cent (12.50),
- **Rhythm**: yearly, half-yearly, quarterly or monthly,
- **Applies from**: the month from whose first day the rate applies,
- **Due after days**: how many days after the start of the period the fee is due.

A fee type has only one rate from a given month. You enter a raise as a new rate from the month it applies; the old one stays in the history.

## Reductions {#ermaessigungen}

Under **Reductions** you create the kinds, such as “Pupils 50 %” or “Family discount €10.00”, with or without **Proof needed**. A kind a member has can be deleted only once you removed the assignments. “Proof needed” cannot be switched off while a member has a proof check date for it.

With **Assign reduction** you find the member by name or number and enter from when to when the reduction applies (empty: without end) and when you checked the proof. The module never stores the proof itself. A member has at most one reduction at a time; if two overlap, the dialog says so.

## Payers {#zahler}

Under **Payers** every member is listed with who pays the fee and how: by **bank transfer** or **direct debit**. With **Edit** you choose “pays themselves” or another member, for example a parent for the children. There are no chains: whoever pays for others has no payer. **Remove entry** deletes the row; the preview of the charge run then points to the member without a payer.
