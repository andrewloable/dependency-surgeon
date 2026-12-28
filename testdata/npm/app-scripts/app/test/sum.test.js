const test = require('node:test');
const assert = require('node:assert');
const { sum } = require('../src/sum');

test('sum', () => {
  assert.strictEqual(sum('ab'), 195);
});
