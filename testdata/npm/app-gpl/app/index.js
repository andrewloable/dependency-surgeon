const { title } = require('./src/title');

console.log(title(process.argv.slice(2).join(' ')));
