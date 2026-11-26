# Donation receipts

A **donation receipt** (short: receipt) is what the donor needs for the tax return. Receipts for money donations and gifts in kind are issued by those with the right **Issue donation receipts**. The list under **Receipts** is shown to everyone who may view the donations: number, kind, donor, day, amount, state and where the address came from. Members appear with their names only for those who may enter donors, otherwise as “Member”. How to enter donors and donations is described under [Donations](/hilfe/spenden).

First the module needs the club data, the answer whether the receipts should state “not a membership fee”, the confirmation that the server including the key file `core.key` is backed up regularly (without that file the stored receipts cannot be opened any more), and a valid **notice** – the letter of the tax office that the club is charitable. It also names the **assessment period**: the years for which the tax office checked the club (see [Settings](/hilfe/spenden#einstellungen)). If something is missing, the buttons to issue are off and a note leads to the settings.

## Issuing {#ausstellen}

A **single receipt** is issued at the donation: on **Donations** or at the donor with **Issue receipt**. The **collective receipt** takes all open donations of a donor in one year; you find it at the donor under **Receipts** with the choice of year. A gift in kind always gets a **receipt for a gift in kind** of its own, never a collective receipt (see [Gifts in kind](/hilfe/spenden-sachspende#bestaetigung)).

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

With **Confirm numbers** you enter the **highest number on paper** per year, only the serial number (7 of 2026-0007), 0 if there is none. Less than the receipts stored already is not possible. New receipts then get the next number; the gap shows in the [list of numbers](#nummernliste). Without the right to issue you only see the notice and ask the treasurer.

## Year-end run {#jahreslauf}

At the end of the year the **year-end run** issues a receipt to every donor with open donations in a year at once: a single receipt for one donation, a collective receipt for more. You start it under **Receipts** with **Year-end run**; the year before is chosen.

1. **Preview**: it issues nothing and shows how many donors are ready, whose address is missing and who is skipped (such as erased members). If a member's address is missing, open the entry and enter it; left empty, the member is skipped. The address is only for this run and is gone as soon as you leave the page.
2. **Issue**: the same two boxes as for a single receipt. With many donors it runs in parts; **Stop** ends after the current part, **Continue** carries on. What was issued always stays.
3. **Result**: print the receipts in blocks of 50, one window per button. The skipped are listed with the reason; you can issue them one by one later.

## Simplified proof {#nachweis}

For a donation of up to 300 € by transfer, direct debit or cash paid in at a bank, the tax office accepts the donor's bank statement with a document of the club. You issue this **simplified proof** at the donation, in two steps like a receipt (preview, then the box and **Issue**). It has no number and no address; the donation then shows "simplified proof" and gets no receipt any more. **Duplicate** prints it again. Under **Receipts** you find the proofs of the year.

## List of numbers {#nummernliste}

The **list of numbers** (under **Receipts**) shows every number of a year for the audit of the books, with day, kind, state, amount and replacement, plus gaps – without names or reasons of revocations. On top it says whether the **chain** is complete: every receipt carries a check value built on the one before, so a missing or changed one shows. If the chain is broken, tell the administrators the number and compare with the papers. A gap after a restore is explained and fine. **Print** opens the list to print.

## Email to members {#mail}

Under **Settings** is the switch **Tell members by email when a receipt is issued**. It is **off** from the start. If you switch it on and save, every member **with an account** gets a short email soon after a receipt is issued (single or in the yearly run): "Your donation receipt is ready", with a link to [My donations](#meine-spenden). The email names **no amount, no number and no name** and has no attachment; the member sees the copy only after signing in. The signed original still comes from the treasurer. **Who gets it:** only members with an account at VereinOS. External donors and members without an account get no email. Only VereinOS itself knows the address, not the module. **From when:** only for receipts issued after switching it on; older ones get no email. VereinOS sends at the pace of the club's mailbox; expect minutes, for the yearly run hours. **Revocation:** if you revoke a receipt before the email went out, none goes out. If it is already on its way, it still arrives; the link then shows no copy any more. **Objection:** the email is a message about the donation and has no unsubscribe link. A member who does not want it turns to the club, which can switch it off.

## My donations {#meine-spenden}

This is how you find your donation receipt for the tax return: under **Meine Spenden** (My donations) you see what the club has recorded as your donations – your donations (day, amount, purpose, for a gift in kind its description, and whether there is a donation receipt or a simplified proof for them) and your donation receipts with number, day, amount and state. Only you see your details here. If nothing is shown or something is missing, ask your club's treasurer.

**Abschrift ansehen** (View copy) opens a valid donation receipt as it was issued, with the footer "Abschrift für deine Unterlagen – keine Zuwendungsbestätigung" (copy for your records – not a donation receipt). This works for a donation receipt for a gift in kind as well. The copy is **not a donation receipt** for the tax office, as it carries no signature: the tax office only accepts the signed original, which you get from your club's treasurer. A donation receipt marked "invalid" was withdrawn and has no copy; if it says "replaced by no. …", use the new one. Every view of a copy is recorded in the audit log for security; it does not count as a print, so the treasurer's original stays the original.

For the treasurer: the page needs no right in the module. The module recognises a member by their account; without a right it is so far only reachable by a link (the address of the module with `/mine`), with a right it is in the menu.
