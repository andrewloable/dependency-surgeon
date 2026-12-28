const test = require('node:test');
const assert = require('node:assert');
const { parseSize, parseDuration } = require('..');

test('parseSize empty', () => {
  assert.throws(() => parseSize(''), RangeError);
});

test('parseDuration empty', () => {
  assert.throws(() => parseDuration(''), RangeError);
});
