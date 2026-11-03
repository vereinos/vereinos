// The keeper data for the head of the medicine record (Art. 108 VO (EU)
// 2019/6), after Stockkarte's holding page. The Go server checks them
// (modules/imkerei/internal/api/keeper.go).

/** Limits of the server, in characters (code points) after trimming. */
export const MAX_KEEPER_NAME = 200;
export const MAX_KEEPER_ADDRESS = 500;
export const MAX_REGISTRATION_NUMBER = 50;

/** GET /api/users/keeper-profile: every field is null without data. */
export interface KeeperProfile {
  name: string | null;
  /** Lines separated by "\n". */
  address: string | null;
  registrationNumber: string | null;
  updatedAt: string | null;
}

/** PUT /api/users/keeper-profile replaces all three; all null deletes the data. */
export interface KeeperProfileInput {
  name: string | null;
  address: string | null;
  registrationNumber: string | null;
}
