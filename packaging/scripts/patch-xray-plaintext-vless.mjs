import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

/* The bundled core keeps accepting legacy plaintext VLESS outbounds
   (security "none", encryption "none") whose server address is a public IP.
   Stock xray-core rejects those at config load. This script copies the pinned
   module outside GOMODCACHE, patches only infra/conf/xray.go, and leaves a
   build-ready source tree for the release workflow. */

function makeWritable(dir) {
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      fs.chmodSync(full, 0o755);
      makeWritable(full);
    } else {
      fs.chmodSync(full, 0o644);
    }
  }
}

const scriptDir = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(scriptDir, '..', '..');

const moduleDir = execFileSync(
  'go',
  ['list', '-m', '-f', '{{.Dir}}', 'github.com/xtls/xray-core'],
  { cwd: repoRoot, encoding: 'utf8' },
).trim();
if (!moduleDir) {
  throw new Error('could not resolve the xray-core module directory');
}

const outDir = path.join(repoRoot, 'build', 'xray-src');
fs.rmSync(outDir, { recursive: true, force: true });
fs.cpSync(moduleDir, outDir, { recursive: true });
makeWritable(outDir);

const sourcePath = path.join(outDir, 'infra', 'conf', 'xray.go');
const source = fs.readFileSync(sourcePath, 'utf8');
const guard = /(if requiresTransportSecurity\(vlessCfg\.Address\) \{\r?\n(\s*))return errors\.New\("vless without TLS or other encryption is prohibited unless the server address is a private IP or domain"\)/;
const match = source.match(guard);
if (!match) {
  throw new Error('plaintext VLESS transport-security guard not found in ' + sourcePath);
}

const indent = match[2];
const replacement = [
  `${match[1]}/* bettercallakbar: keep legacy plaintext VLESS outbounds working in the bundled core. */`,
  `${indent}return nil`,
].join('\n');
const patched = source.replace(guard, () => replacement);
fs.writeFileSync(sourcePath, patched, 'utf8');

console.log('patched xray-core source ->', outDir);
console.log('patched file ->', sourcePath);
