import path from 'node:path';
import { fileURLToPath } from 'node:url';

/** The flow of a test file: its path below flows/ without .spec.ts (or .ts, for the set-up). */
export function flowOf(file: string): string {
  const rel = path.relative(path.join(path.dirname(fileURLToPath(import.meta.url)), '..', 'flows'), file);
  return rel.split(path.sep).join('/').replace(/(\.spec)?\.ts$/, '');
}
