import assert from 'node:assert/strict';
import { test } from 'node:test';
import { crc32, ods, ODS_MEDIA_TYPE, storedZip } from './ods.ts';

test('crc32 has the check value of CRC-32', () => {
  assert.equal(crc32(Buffer.from('123456789')), 0xcbf43926);
});

test('storedZip writes local headers, the directory and its end', () => {
  const zip = storedZip([
    ['a', 'xyz'],
    ['b/c', ''],
  ]);
  assert.equal(zip.readUInt32LE(0), 0x04034b50);
  assert.equal(zip.subarray(30, 31).toString(), 'a');
  assert.equal(zip.subarray(31, 34).toString(), 'xyz');
  const end = zip.length - 22;
  assert.equal(zip.readUInt32LE(end), 0x06054b50);
  assert.equal(zip.readUInt16LE(end + 10), 2);
  const dir = zip.readUInt32LE(end + 16);
  assert.equal(zip.readUInt32LE(dir), 0x02014b50);
  assert.equal(zip.readUInt32LE(dir + 16), crc32(Buffer.from('xyz')));
  assert.equal(dir + zip.readUInt32LE(end + 12), end);
});

test('ods starts with the stored media type and escapes names and cells', () => {
  const file = ods({ 'A & B': [['<x>', '2020-01-02']] });
  assert.equal(file.subarray(30, 38).toString(), 'mimetype');
  assert.equal(file.subarray(38, 38 + ODS_MEDIA_TYPE.length).toString(), ODS_MEDIA_TYPE);
  const text = file.toString('utf8');
  assert.match(text, /table:name="A &amp; B"/);
  assert.match(text, /<text:p>&lt;x><\/text:p>/);
  assert.match(text, /office:value-type="date" office:date-value="2020-01-02"/);
});
