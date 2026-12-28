const { slugify, truncate } = require('minilib');

exports.title = (s) => truncate(slugify(s), 20);
