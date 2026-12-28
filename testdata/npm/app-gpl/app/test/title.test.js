const test = require('node:test');
const assert = require('node:assert');
const { title } = require('../src/title');

test('title', () => {
  assert.strictEqual(title('Hello, World!'), 'hello-world');
  assert.strictEqual(title('  --A  B--  '), 'a-b');
  assert.strictEqual(title('The quick brown fox jumps over'), 'the-quick-brown-fox-');
  assert.strictEqual(title(''), '');
});
