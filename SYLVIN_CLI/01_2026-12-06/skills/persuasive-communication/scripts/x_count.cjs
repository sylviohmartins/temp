// Optional dependency: install twitter-text@3.1.0 in this directory after review.
const fs = require('node:fs');
const {parseTweet} = require('twitter-text');
const {weightedLength, valid} = parseTweet(fs.readFileSync(0,'utf8'));
process.stdout.write(JSON.stringify({weightedLength,valid}));
