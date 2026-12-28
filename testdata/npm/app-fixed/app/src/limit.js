const { parseSize } = require('./thirdparty/parselib');

exports.limit = (s) => parseSize(s);
