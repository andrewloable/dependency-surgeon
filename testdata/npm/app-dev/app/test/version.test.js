const test = require('node:test');
const assert = require('node:assert');
const { version } = require('../src/version');

test('version', () => {
  assert.strictEqual(version(), '1.0.0');
});
