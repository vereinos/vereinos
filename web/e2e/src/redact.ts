import { readdirSync, readFileSync } from 'node:fs';
import path from 'node:path';
import { CORE_DIR } from './core.ts';
import { env } from './env.ts';
import { plain, strip } from './findings.ts';

/** What stands in the output instead of a secret. */
export const BLACKED_OUT = '<geschwärzt>';

/**
 * The forms a secret may take in a text: as it is and, for the setup code
 * (ABCDE-FGHIJ-…), without its hyphens, as the core accepts it too.
 * Secrets shorter than 8 characters are left out, so an empty or tiny
 * value never blacks out half the report.
 */
export function forms(secrets: readonly string[]): string[] {
  const out = new Set<string>();
  for (const s of secrets) {
    for (const f of [s, s.replace(/-/g, '')]) if (f.length >= 8) out.add(f);
  }
  // Longest first: a shorter form inside a longer one must not leave a rest.
  return [...out].sort((a, b) => b.length - a.length);
}

/** text with every form of every secret replaced by BLACKED_OUT. */
export function redact(text: string, secrets: readonly string[]): string {
  let out = text;
  for (const f of forms(secrets)) out = out.split(f).join(BLACKED_OUT);
  return out;
}

/**
 * The private keys of the passkeys in dir (src/core.ts writes them there,
 * in /tmp of the runner, never into the output directory), in the forms
 * Chromium hands them out (base64) and a URL-safe one.
 */
export function passkeySecrets(dir: string): string[] {
  let files: string[];
  try {
    files = readdirSync(dir).filter((f) => f.endsWith('.json'));
  } catch {
    return [];
  }
  const out: string[] = [];
  for (const f of files) {
    try {
      const key = (JSON.parse(readFileSync(path.join(dir, f), 'utf8')) as { privateKey?: unknown }).privateKey;
      if (typeof key === 'string' && key) out.push(key, key.replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, ''));
    } catch {
      // Not a passkey file.
    }
  }
  return out;
}

/**
 * The secrets of this run, blacked out of everything the reporter writes:
 * the one-time code of the core, the backup identities of the restore
 * and the private keys of the passkeys the set-up left in /tmp of the
 * runner.
 */
export function runSecrets(): string[] {
  return [env.setupCode, ...identityKeys(env.restoreIdentity), ...identityKeys(env.restoreOther), ...passkeySecrets(CORE_DIR)].filter(Boolean);
}

/** The secret keys (AGE-SECRET-KEY-…) in the output of vos-core backup keygen, without its comments. */
export function identityKeys(text: string): string[] {
  return text
    .split(/\r?\n/)
    .map((l) => l.trim())
    .filter((l) => /^AGE-SECRET-KEY-/i.test(l));
}

/** A message for the report: stripped, blacked out and only then cut to max. */
export function clean(text: string, secrets: readonly string[], max = 300): string {
  return plain(redact(strip(text), secrets), max);
}
