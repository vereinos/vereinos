# Connecting AI applications

You can connect an AI application such as Claude, ChatGPT or your development environment to your account. It then asks the club itself instead of you copying data. It only reads, it cannot change anything, and it may never do more than your account.

Your account needs the right "Connect AI applications" for this. By default nobody holds it, not even the administration; it is given through a role.

## Setting up {#einrichten}

1. In the AI application, add an MCP server (also called "connector" or "integration").
2. As its address, enter the address of your club with `/mcp` at the end, such as `https://verein.example/mcp`.
3. The application sends you to sign in at VereinOS. VereinOS then shows which application wants to connect and what it may read.
4. Check the **address of the application** and choose "Allow". VereinOS asks for your passkey or code once more.

## What it can read {#werkzeuge}

- Name of the club and version of VereinOS
- Your display name and your rights
- With the right "Read members": the number of members – numbers only, no names
- From active modules (such as beekeeping): what the module offers as a reading tool and you may see there with your rights. The page "Connect" shows these tools by module. If it says "Passes personal data to the application", the application also reads details about people, such as names in notes.

If the administration later activates another module or you get a new right, a connected application can also use its reading tools without VereinOS asking again. If you do not want that, disconnect it.

Every call is in the audit log, without contents. What the application reads goes to it and to its provider, possibly outside the EU.

## Disconnecting {#trennen}

Under "Security" you see all connected applications. "Disconnect" ends the access at once. If you do not use a connection for 30 days, it ends by itself.
