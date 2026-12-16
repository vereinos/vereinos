// ChatStore.send while files are not up: it sends nothing and keeps
// draft and files, whatever the composer shows.
import { describe, expect, it } from 'vitest';
import { ChatStore } from './lib/chat';
import { calls, flush, json, stubApi } from './test/helpers';

const UPLOADS = 'POST /api/v1/conversations/1/uploads';
const MESSAGES = 'POST /api/v1/conversations/1/messages';

describe('ChatStore.send', () => {
  it.each([
    {
      name: 'a failed file',
      upload: () => json({ error: 'file_too_large' }, 413),
      files: 1,
      statuses: ['error'],
      code: 'failed_files',
    },
    {
      // The store uploads one file at a time: the first is uploading, the
      // second queued.
      name: 'files uploading and queued',
      upload: () => new Promise<Response>(() => {}),
      files: 2,
      statuses: ['uploading', 'queued'],
      code: 'uploading',
    },
  ])('with $name returns $code and keeps draft and files', async ({ upload, files, statuses, code }) => {
    const mock = stubApi({
      [UPLOADS]: upload,
      [MESSAGES]: () => json({}, 201),
    });
    const store = new ChatStore();
    store.setDraft(1, 'Hallo');
    store.attach(
      1,
      Array.from({ length: files }, (_, i) => new File(['0123456789'], `f${i}.txt`)),
    );
    await flush();
    const before = store.getState().uploads.get(1);
    expect(before?.map((f) => f.status)).toEqual(statuses);

    expect(await store.send(1, 'Hallo')).toBe(code);

    expect(calls(mock)).not.toContain(MESSAGES);
    expect(store.draft(1)).toBe('Hallo');
    expect(store.getState().uploads.get(1)).toBe(before);
  });
});
