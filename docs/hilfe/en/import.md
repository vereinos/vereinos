# Importing members

With the import you take over your member list from Excel, LibreOffice or another program. You find it under **Administration → Import**. It creates all members at once or, as long as there is an error in the file, nobody. Nothing changes until the last button.

## Preparing the file {#datei}

The first row must hold the headers, such as given name, family name, joining date, email, phone, street, postal code and city. Separate columns for street, postal code and city matter: if everything is in one cell, the import does not split it. If you erased someone on request, remove that person from the file first.

In the step **Map the columns** VereinOS suggests a column for every field. Check the suggestions; what you do not map stays out.

## Questions {#rueckfragen}

If your file leaves something open, the wizard asks once for all rows:

- **Turning on details:** VereinOS stores email, phone or address only if your club has turned them on. Each one says what it is for and when it is deleted. They are turned on only when you press **Import**. Anyone with the right **Set up the club** may do that. The import works without them too.
- **Joining date:** if it is missing, you choose one date for all rows without one.
- **Duplicate rows:** if two rows have the same name and the same date, the wizard shows where they differ. If it is the same person, you leave out one row. If they really are two people, choose **Are different people, take over both**: both are created and keep their date. If some of them are in the member list already and others are not, look up who is missing under **Administration → People** in a second browser window. Leave out the rows of everyone who is still missing. If several rows stay, choose **Are different people** for them again. Add the missing people under **Administration → People** after the import, or right away if there is nothing else to import.
- **Missing zero:** spreadsheet programs like to turn 01067 into 1067. VereinOS adds the zero to German postal codes and to phone numbers if you say yes.

**Later** remembers the mapping, but neither the file nor your answers.

## Preview {#vorschau}

The preview shows how many members are new and what you should still check. Look closely at **Perhaps in the club already**: these names are in the member list with another joining date and would be there twice after the import. If there are many, VereinOS imports only once you tick a box to confirm that you really want to create them as new members. If you meant to change members you have already, stop and take the way under [Adding contact data later](#nachtragen). The preview shows errors with the row of your file. Correct them there and choose the file once more.

## Adding contact data later {#nachtragen}

People who are in the member list already get no contact data from another list, so that nothing ends up with the wrong person. This is how you add it:

1. Export the member list under **Administration → Export** with the choice **To edit and import again**, as XLSX or CSV. The button **To the export** on the page after the import selects this for you.
2. Add the details in the file. Leave the column “id” (“VereinOS-Kennung” in a file with German headers) as it is: VereinOS recognizes the person by it.
3. Import the file again under **Administration → Import**.

Empty cells change nothing; the import never deletes anything. The exported file holds contact data: keep it safe and delete it when you are done.

## Importing lists into a module {#listen}

Some modules accept lists of their own, such as your dogs. **Administration → Import** then first asks what you want to import. You need the right for that list. The table has the headings at the top and one entry per row below. **Download template** gives you an empty table with the right headings.

- **Members in the table** are recognised by their membership number or name. Given name and family name may be in two columns. Write the name exactly as in your member list.
- **Number not found?** Excel drops zeros at the start and turns 0012 into 12. Enter the number as text or use the name. The template keeps the zeros.
- **This goes out** shows every column the module receives. It receives nothing until you click the button there. Free text goes out as it is in the table: it must not contain details about operations or missing persons.
- **Not sure whether it was saved?** Then no clear answer arrived. Wait a minute and click **Check again**. Nothing is created twice.

Either everything is imported or nothing. The import does not change what is already there.

## Permission for members {#erlaubnis}

If members occur in a list, the module receives an identifier for each of them, but neither name nor membership number from the member field. Somebody who may manage modules has to allow that first, once per list. If you may do so yourself, click **Read and allow** in the wizard. Otherwise ask that person; with **Later** you carry on afterwards. If an update changes the list, VereinOS asks again. You withdraw the permission on the [page of the module](/hilfe/module-faehigkeiten#einlesen).
