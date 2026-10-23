import { useCallback } from 'react';
import { ApiError, needsSecondFactor } from './auth';
import { useAuth } from './auth-context';

/**
 * What a page shows for a failed member request:
 * - unauthenticated: nothing new; the guard sends to the sign-in page.
 * - invalid: field errors (400 "invalid"), shown at the fields.
 * - forbidden, notFound: own texts.
 * - error: network, timeout, 5xx, invalid_body, 413, 415, odd answers; with "try again".
 */
export type ApiProblem = 'unauthenticated' | 'invalid' | 'forbidden' | 'notFound' | 'error';

export function apiProblem(err: unknown): ApiProblem {
  if (!(err instanceof ApiError)) return 'error';
  switch (err.status) {
    case 401:
      return 'unauthenticated';
    case 403:
      return 'forbidden';
    case 404:
      return 'notFound';
    case 400:
      return err.code === 'invalid' && Object.keys(err.fields).length > 0 ? 'invalid' : 'error';
  }
  return 'error';
}

/**
 * apiProblem, plus: a 401 reads the session again, so the guard can send to
 * /anmelden; so does a 403 second_factor_required, so the guard shows the
 * page that asks for a second factor.
 */
export function useApiError(): (err: unknown) => ApiProblem {
  const { refresh } = useAuth();
  return useCallback(
    (err: unknown) => {
      const problem = apiProblem(err);
      if (problem === 'unauthenticated' || needsSecondFactor(err)) void refresh();
      return problem;
    },
    [refresh],
  );
}
