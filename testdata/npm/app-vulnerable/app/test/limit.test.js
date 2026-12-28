const test = require('node:test');
const assert = require('node:assert');
const { limit } = require('../src/limit');

test('limit', () => {
  assert.strictEqual(limit('3'), 3);
  assert.strictEqual(limit('10k'), 10240);
  assert.strictEqual(limit('5m'), 5242880);
});
