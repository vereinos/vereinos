import { afterEach, vi } from 'vitest';

// jsdom has no WebAuthn. stubWebAuthn() installs PublicKeyCredential with the
// JSON helpers and navigator.credentials; the parse helpers pass options through.
export function stubWebAuthn() {
  const credential = (json: unknown) => ({ type: 'public-key', toJSON: () => json });
  const create = vi.fn(async (_: CredentialCreationOptions) => credential({ id: 'new-cred' }) as unknown as Credential);
  const get = vi.fn(async (_: CredentialRequestOptions) => credential({ id: 'cred' }) as unknown as Credential);
  class FakePublicKeyCredential {
    static parseCreationOptionsFromJSON = vi.fn((o: unknown) => ({ parsed: o }));
    static parseRequestOptionsFromJSON = vi.fn((o: unknown) => ({ parsed: o }));
  }
  vi.stubGlobal('PublicKeyCredential', FakePublicKeyCredential);
  Object.defineProperty(window.navigator, 'credentials', {
    configurable: true,
    value: { create, get },
  });
  return { create, get, PublicKeyCredential: FakePublicKeyCredential };
}

export function notAllowed() {
  return new DOMException('The operation either timed out or was not allowed.', 'NotAllowedError');
}

afterEach(() => {
  delete (window.navigator as { credentials?: unknown }).credentials;
});
