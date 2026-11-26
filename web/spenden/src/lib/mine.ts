import type { ReceiptKind } from '@/types';
import { request, requestBlob } from './api';

/** A donation as its donor sees it on "Meine Spenden": no IDs of receipts or proofs. */
export interface MyDonation {
  id: string;
  received_on: string;
  kind: 'MONEY' | 'IN_KIND' | 'WAIVER';
  amount_cents: number;
  earmark: string | null;
  /** The description of a gift in kind; null for other kinds and while the data key does not open it. */
  description: string | null;
  covered: null | { kind: 'receipt'; number: string } | { kind: 'proof' };
}

/** A receipt as its donor sees it: no address, no check value. */
export interface MyReceipt {
  id: string;
  number: string;
  kind: ReceiptKind;
  issued_on: string;
  total_cents: number;
  state: 'ISSUED' | 'REVOKED';
  replaced_by_number: string | null;
}

/** GET /api/my: empty lists for anyone the server finds no donor for. */
export interface MyData {
  donations: MyDonation[];
  receipts: MyReceipt[];
}

export const myKey = ['my'] as const;

export const myApi = {
  my: () => request<MyData>('GET', '/api/my'),
  /** The copy of an own valid receipt with the footer "Abschrift …"; never an original, no print. */
  copy: (id: string) => requestBlob(`/api/my/receipts/${encodeURIComponent(id)}/copy`, {}),
};
