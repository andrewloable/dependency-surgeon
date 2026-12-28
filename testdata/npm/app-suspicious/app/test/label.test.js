const test = require('node:test');
const assert = require('node:assert');
const { label } = require('../src/label');

test('label', () => {
  assert.strictEqual(label('Ada', 'Lovelace'), 'Lovelace, Ada');
});
