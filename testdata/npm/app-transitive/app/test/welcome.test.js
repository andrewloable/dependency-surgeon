const test = require('node:test');
const assert = require('node:assert');
const { welcome } = require('../src/welcome');

test('welcome', () => {
  assert.strictEqual(welcome('  Ada   Lovelace '), 'Hello, Ada Lovelace!');
});
