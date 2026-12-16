'use strict';
/**
 * Build dist/hishumi-video-processor.zip from the current directory.
 * Run AFTER linux-x64 deps are installed:
 *   npm run package:linux
 */
const { execFileSync } = require('node:child_process');
const fs = require('node:fs');
const path = require('node:path');

const root = path.resolve(__dirname, '..');
const dist = path.join(root, 'dist');
const zipPath = path.join(dist, 'hishumi-video-processor.zip');

function main() {
  if (!fs.existsSync(path.join(root, 'index.js'))) throw new Error('index.js missing');
  const nm = path.join(root, 'node_modules');
  if (!fs.existsSync(nm)) throw new Error('node_modules missing — npm run package:linux first');
  if (!fs.existsSync(path.join(nm, '@aws-sdk', 'client-s3'))) {
    throw new Error('@aws-sdk/client-s3 missing from node_modules');
  }

  fs.mkdirSync(dist, { recursive: true });
  if (fs.existsSync(zipPath)) fs.rmSync(zipPath);

  const stage = path.join(dist, '.stage');
  fs.rmSync(stage, { recursive: true, force: true });
  fs.mkdirSync(stage, { recursive: true });
  fs.copyFileSync(path.join(root, 'index.js'), path.join(stage, 'index.js'));
  fs.copyFileSync(path.join(root, 'package.json'), path.join(stage, 'package.json'));
  fs.cpSync(nm, path.join(stage, 'node_modules'), { recursive: true });

  execFileSync('powershell', [
    '-NoProfile',
    '-Command',
    `Compress-Archive -Path '${stage}\\*' -DestinationPath '${zipPath}' -Force`,
  ], { stdio: 'inherit' });

  fs.rmSync(stage, { recursive: true, force: true });
  const sizeMb = fs.statSync(zipPath).size / (1024 * 1024);
  console.log(`ZIP: ${zipPath}`);
  console.log(`Size: ${sizeMb.toFixed(2)} MB`);
  if (sizeMb > 50) console.warn('WARNING: >50 MB — Console direct upload limit.');
}

main();
