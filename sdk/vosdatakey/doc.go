// Package vosdatakey uses the data key the core derives for a module
// (sdk/datenschluessel.md, VOS_DATA_KEY_FILE) on the standard library
// only:
//
//   - Load and New take the raw key of KeySize bytes;
//   - Derive gives the key of one purpose, named by its HKDF-SHA256 info,
//     with AES-256-GCM: Seal returns nonce‖ciphertext‖tag with a random
//     12-byte nonce, Open takes it back;
//   - HMAC and Check sign with the key of a purpose: a pseudonym to find a
//     value again, and the key check a module stores to notice a changed
//     data key.
//
// One purpose, one info: never use the same info for two purposes or for
// both Derive and HMAC. The additional data binds a sealed value to its
// column and record; join its parts with a zero byte.
// modules/beitraege/internal/crypt is the first user; a module never
// copies this logic, it imports this package.
package vosdatakey
