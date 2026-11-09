-- The AI gateway (package core/internal/ai, docs/datenschutz/ki.md): the
-- one provider the core sends AI tasks to and the tasks it may get. No row
-- means the AI is off, which is the default; `vos-core ai remove` deletes
-- the row with the API key. Requests and answers are never stored.

-- At most one row.
CREATE TABLE ai_settings (
	id                 INTEGER PRIMARY KEY CHECK (id = 1),
	-- Provider type; openai is the chat completions API (llama.cpp server,
	-- Ollama, vLLM, Mistral and others).
	kind               TEXT NOT NULL CHECK (kind IN ('openai')),
	-- Base URL without trailing slash; plain http only to loopback or
	-- private addresses (checked in Go when set and when connecting).
	base_url           TEXT NOT NULL CHECK (length(base_url) BETWEEN 8 AND 512 AND (base_url GLOB 'https://*' OR base_url GLOB 'http://*')),
	model              TEXT NOT NULL CHECK (length(model) BETWEEN 1 AND 200),
	-- AES-GCM (nonce || ciphertext) with a key derived from core.key; NULL
	-- if the provider needs no key. Never the plain key.
	api_key_enc        BLOB NULL CHECK (api_key_enc IS NULL OR length(api_key_enc) BETWEEN 29 AND 1052),
	-- JSON list of the task IDs the provider may get (e.g. ["import.mapping"]).
	tasks              TEXT NOT NULL CHECK (json_valid(tasks) AND json_type(tasks) = 'array'),
	-- ISO 3166-1 alpha-2 code of the country of the provider, or local for
	-- a service in the club's own network.
	country            TEXT NOT NULL CHECK (country = 'local' OR (length(country) = 2 AND country NOT GLOB '*[^A-Z]*')),
	-- Name of the provider for the record of processing activities; ''
	-- means its host.
	recipient          TEXT NOT NULL DEFAULT '' CHECK (length(recipient) <= 200),
	-- Safeguard of a transfer to a third country: adequacy or scc; '' in
	-- the EU/EEA and for local.
	safeguard          TEXT NOT NULL DEFAULT '' CHECK (safeguard IN ('', 'adequacy', 'scc')),
	-- 1 if the administration states a data processing agreement (Art. 28
	-- GDPR) with the provider.
	processor_contract INTEGER NOT NULL DEFAULT 0 CHECK (processor_contract IN (0, 1)),
	updated_at         TEXT NOT NULL CHECK (updated_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*Z')
) STRICT;
