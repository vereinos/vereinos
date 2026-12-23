# Importing members

With the import you take over your member list from Excel, LibreOffice or another program. You find it under **Administration → Import**. It creates all members at once or, as long as there is an error in the file, nobody. Nothing changes until the last button.

## Preparing the file {#datei}

The first row must hold the headers, such as given name, family name, joining date, email, phone, street, postal code and city. Separate columns for street, postal code and city matter: if everything is in one cell, the import does not split it. If you erased someone on request, remove that person from the file first.

In the step **Map the columns** VereinOS suggests a column for every field. Check the suggestions; what you do not map stays out.

## Questions {#rueckfragen}

If your file leaves something open, the wizard asks once for all rows:

- **Turning on details:** VereinOS stores email, phone or address only if your club has turned them on. Each one says what it is for and when it is deleted. They are turned on only when you press **Import**. Anyone with the right **Set up the club** may do that. The import works without them too.
- **Joining date:** if it is missing, you choose one date for all rows without one.
- **Duplicate rows:** if two rows have the same name and the same date, the wizard shows where they differ. You give one of them its own date, or leave it out if it is the same person.
- **Missing zero:** spreadsheet programs like to turn 01067 into 1067. VereinOS adds the zero to German postal codes and to phone numbers if you say yes.

**Later** remembers the mapping, but neither the file nor your answers.

## Preview {#vorschau}

The preview shows how many members are new and what you should still check. Look closely at **Perhaps in the club already**: these names are in the member list with another joining date and would be there twice after the import. The preview shows errors with the row of your file. Correct them there and choose the file once more.

## Adding contact data later {#nachtragen}

People who are in the member list already get no contact data from another list, so that nothing ends up with the wrong person. This is how you add it:

1. Export the member list with identifier, names, joining date and the contact data. The button **To the export** on the page after the import selects this for you.
2. Add the details in the file. Leave the column “id” as it is: VereinOS recognizes the person by it.
3. Import the file again under **Administration → Import**.

Empty cells change nothing; the import never deletes anything. The exported file holds contact data: keep it safe and delete it when you are done.
