const { run } = require('pluginlib');

exports.shout = (s) => run('upper', s);
