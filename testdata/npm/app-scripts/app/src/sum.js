const { checksum } = require('nativelib');

exports.sum = (s) => checksum(s);
