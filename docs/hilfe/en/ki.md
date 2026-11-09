# Setting up the AI

In assistants, VereinOS can ask an AI for a **suggestion**, such as which column of a member list goes where. The AI decides nothing: only what a person confirms takes effect. It is off by default. You set it up under "Administration → Club → AI"; this needs the right "Set up the AI".

When you save, test or remove, VereinOS asks for your passkey or code once more. The setup decides where data of the club goes.

## Service {#dienst}

- **Address:** The base URL of the service, such as `https://api.mistral.ai/v1`. The service must offer the OpenAI interface, like llama.cpp, Ollama, vLLM or Mistral. The host name must not contain accented letters; enter such a name in the form `xn--…` (punycode).
- **Model:** The name as the service calls it.
- **Tasks:** Only ticked tasks go to the AI. What goes out is pseudonymised: names and values never go out in plain text.

## Where the data is processed {#ort}

- **In your own network:** The service runs on a computer or server of the club, such as llama.cpp. The address must then be in your own network (e.g. `http://192.168.1.20:8080/v1`). No third party gets any data.
- **At a provider:** Enter the country where the provider processes the data, and its name. Both appear in the record of processing activities. A provider on the internet needs `https://`.

## Outside the EU and the EEA {#drittland}

If the country is outside the EU and the EEA, the transfer is only allowed with a safeguard:

- **Adequacy decision:** The EU Commission has decided that the country or the provider ensures an adequate level of data protection.
- **Standard contractual clauses:** The club has agreed the clauses of the EU Commission with the provider.

The club checks whether the safeguard holds. VereinOS puts your statement into the record of processing activities.

## Processing on behalf {#auftragsverarbeitung}

A provider processes data on behalf of the club. This needs an agreement under Art. 28 GDPR, which many providers offer. Once you have one, tick "A data processing agreement is in place". The record of processing activities says whether there is one.

## Key {#schluessel}

The field for the API key stays empty after saving; "Set" shows that one is stored. If you leave it empty, the key stays. "Remove key" deletes it when you save.

If you change the address so that it points to another service (another host name, port or `http`/`https`), VereinOS does not take the stored key along. Enter the key for the new service then, or remove it. That way a key never goes to a foreign service.

## Testing the connection {#test}

The test sends a fixed text without personal data to the saved service. With a provider, this may cost money.

- **No answer within 60 seconds:** The service is slow or stuck. A small computer sometimes takes longer.
- **Cannot be reached or error:** Address, model or key are wrong, or the service refuses, for example because the credit is used up.
- **Unexpected answer:** The service answered, but not as expected. Check the model.
- **Key cannot be read:** After reinstalling without the old keys. Enter it again and save.

## Suggestion in the import {#import}

If the task "Import: match the columns of a member list" is ticked, the import of the member list shows the button "Get a suggestion" in the step "Map the columns". Only the button sends anything to the AI: the column headers and, of at most 5 rows, only the shape of the values ("Anna" becomes `Aaaa`), never the values themselves.

- **"The first line holds column headers":** Without the tick, VereinOS replaces every header it does not know by a placeholder; the AI then maps only by the shape of the values. With the tick, headers such as "Membership number" go out readable, so the AI recognises more. If the first line still looks like data (with a date, say), everything is replaced as before. VereinOS always replaces names of members in headers.
- **"AI suggestion"** shows at every field the AI filled in, until you change it. Fields the AI does not name stay as they are. Check the mapping: only what you confirm with "Next", in the preview and when importing takes effect.
- With no answer within 60 seconds, an error of the service or an unusable answer, the mapping stays unchanged; you then map the columns yourself.
