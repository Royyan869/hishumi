'use strict';
/**
 * Build dist/hishumi-image-processor.zip from the current directory.
 * Run AFTER dependencies are installed for the TARGET platform:
 *   Windows local test:  npm run package:win
 *   Lambda (Linux x64):  npm run package:linux   (or Docker — see DEPLOY.md)
 *
 * ZIP layout (Lambda direct upload):
 *   index.js
 *   package.json
 *   node_modules/...
 */
const { execFileSync } = require('node:child_process');
const fs = require('node:fs');
const path = require('node:path');

const root = path.resolve(__dirname, '..');
const dist = path.join(root, 'dist');
const zipPath = path.join(dist, 'hishumi-image-processor.zip');

function main() {
  const indexPath = path.join(root, 'index.js');
  if (!fs.existsSync(indexPath)) throw new Error('index.js missing');
  const nm = path.join(root, 'node_modules');
  if (!fs.existsSync(nm)) throw new Error('node_modules missing — install deps first');
  if (!fs.existsSync(path.join(nm, 'sharp'))) throw new Error('sharp missing from node_modules');

  const sharpPkg = JSON.parse(
    fs.readFileSync(path.join(nm, 'sharp', 'package.json'), 'utf8'),
  );
  const linuxBin = path.join(nm, '@img', 'sharp-linux-x64');
  const hasLinuxSharp = fs.existsSync(linuxBin);
  console.log(`sharp version: ${sharpPkg.version}`);
  console.log(`@img/sharp-linux-x64 present: ${hasLinuxSharp}`);

  fs.mkdirSync(dist, { recursive: true });
  if (fs.existsSync(zipPath)) fs.rmSync(zipPath);

  // Stage only the runtime payload (no tests, no dist, no scripts, no .md).
  const stage = path.join(dist, '.stage');
  fs.rmSync(stage, { recursive: true, force: true });
  fs.mkdirSync(stage, { recursive: true });
  fs.copyFileSync(indexPath, path.join(stage, 'index.js'));
  fs.copyFileSync(path.join(root, 'package.json'), path.join(stage, 'package.json'));
  fs.cpSync(nm, path.join(stage, 'node_modules'), { recursive: true });

  execFileSync(
    'powershell',
    [
      '-NoProfile',
      '-Command',
      `Compress-Archive -Path '${stage}\\*' -DestinationPath '${zipPath}' -Force`,
    ],
    { stdio: 'inherit' },
  );

  fs.rmSync(stage, { recursive: true, force: true });

  const stat = fs.statSync(zipPath);
  const sizeMb = stat.size / (1024 * 1024);
  console.log(`ZIP: ${zipPath}`);
  console.log(`Size: ${sizeMb.toFixed(2)} MB`);
  if (sizeMb > 50) {
    console.warn('WARNING: ZIP > 50 MB — direct Console upload limit; use S3/CLI deployment.');
  }
  if (!hasLinuxSharp) {
    console.warn('WARNING: Linux sharp binaries NOT present — this ZIP is for local testing only, not Lambda.');
  }
}

main();
