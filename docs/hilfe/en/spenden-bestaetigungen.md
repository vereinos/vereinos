# Donation receipts

A **donation receipt** (short: receipt) is what the donor needs for the tax return. Receipts for money donations are issued by those with the right **Issue donation receipts**. The list under **Receipts** is shown to everyone who may view the donations: number, kind, donor, day, amount, state and where the address came from. Members appear with their names only for those who may enter donors, otherwise as “Member”. How to enter donors and donations is described under [Donations](/hilfe/spenden).

First the module needs the club data, the answer whether the receipts should state “not a membership fee”, the confirmation that the server including the key file `core.key` is backed up regularly (without that file the stored receipts cannot be opened any more), and a valid **notice** – the letter of the tax office that the club is charitable. It also names the **assessment period**: the years for which the tax office checked the club (see [Settings](/hilfe/spenden#einstellungen)). If something is missing, the buttons to issue are off and a note leads to the settings.

## Issuing {#ausstellen}

A **single receipt** is issued at the donation: on **Donations** or at the donor with **Issue receipt**. The **collective receipt** takes all open donations of a donor in one year; you find it at the donor under **Receipts** with the choice of year.

Issuing takes two steps:

1. **Open preview**: the receipt opens in a new window, still without a number. Check name, address, amount and date. If the browser blocks the window, allow pop-ups for this page; nothing is issued then.
2. **Issue**: tick the notice on liability (§ 10b(4) EStG) and “I have checked the preview”. Then the module gives the number and the receipt opens to print. The donation then shows “Receipted no. …”.

The module asks the club for the address of a **member**. If the club does not know it, a form appears: enter the address by hand (country DE by default), then the preview runs again. It is used for this one receipt only and not stored. If the club has it on file after all, the module takes that one and says so. For **external** donors the address always comes from the donor's data; if it is missing, enter it at the donor under **Change**.

## Printing and duplicates {#zweitschrift}

Under **Receipts** you print a valid receipt again with **Print**, or you choose up to 50 and take **Print selection**. A receipt printed before carries “Zweitschrift” (duplicate): a copy marked as such, as the donor has the original already. Revoked ones can be neither printed nor chosen. Printing also works while the numbers are still open after a restore.

## Revoking and replacing {#widerruf}

If a receipt was wrong, take **Revoke**: give a reason (up to 200 characters; only for your records, for instance the audit, it does not appear on the receipt) and tick that it becomes invalid. The number stays, the donations are free again. Ask the donor to return the original.

Then the revoked receipt offers **Issue replacement**: choose an open donation of the same donor (single receipt) or a year (collective receipt); then it goes on as when issuing. The new receipt names the old one. A receipt replaced already gets no second replacement.

## After a restore {#wiederherstellung}

If the data were restored from a backup, the module does not know receipts issued after the backup – but they may exist on paper. So that no number is given twice, every page shows a notice, and issuing and revoking are locked.

With **Confirm numbers** you enter the **highest number on paper** per year, only the serial number (7 of 2026-0007), 0 if there is none. Less than the receipts stored already is not possible. New receipts then get the next number; the gap shows in the list of numbers. Without the right to issue you only see the notice and ask the treasurer.
