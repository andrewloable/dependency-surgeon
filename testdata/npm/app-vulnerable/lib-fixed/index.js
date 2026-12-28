// SPDX-License-Identifier: MIT
function parseSize(s) {
  if (s === '') throw new RangeError('parselib: empty input');
  const last = s[s.length - 1];
  const factor = last === 'k' ? 1024 : last === 'm' ? 1048576 : 1;
  return parseInt(s, 10) * factor;
}

function parseDuration(s) {
  if (s === '') throw new RangeError('parselib: empty input');
  const last = s[s.length - 1];
  return parseInt(s, 10) * (last === 'm' ? 60 : 1);
}

function formatSize(n) {
  if (n !== 0 && n % 1048576 === 0) return n / 1048576 + 'm';
  if (n !== 0 && n % 1024 === 0) return n / 1024 + 'k';
  return String(n);
}

module.exports = { parseSize, parseDuration, formatSize };
