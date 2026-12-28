import test from 'node:test';
import assert from 'node:assert';
import { title } from '../src/title.ts';

test('title', () => {
  assert.strictEqual(title('Hello, World!'), 'hello-world');
  assert.strictEqual(title('  --A  B--  '), 'a-b');
});
