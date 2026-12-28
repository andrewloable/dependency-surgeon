// SPDX-License-Identifier: MIT
function parseSize(s) {
  const last = s[s.length - 1];
  const factor = last === 'k' ? 1024 : last === 'm' ? 1048576 : 1;
  return parseInt(s, 10) * factor;
}

exports.parseSize = parseSize;
