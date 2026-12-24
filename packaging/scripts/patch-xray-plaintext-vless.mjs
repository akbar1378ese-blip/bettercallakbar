import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

/* The bundled core keeps accepting legacy plaintext VLESS outbounds
   (security "none", encryption "none") whose server address is a public IP.
   Stock xray-core rejects those at config load. This script copies the pinned
   module outside GOMODCACHE, patches only the needed files, and leaves a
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

function replaceOrThrow(source, from, to, file) {
  if (!source.includes(from)) throw new Error('patch anchor not found in ' + file);
  return source.replace(from, to);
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

const xrayConfPath = path.join(outDir, 'infra', 'conf', 'xray.go');
let xrayConf = fs.readFileSync(xrayConfPath, 'utf8');
const guard = /(if requiresTransportSecurity\(vlessCfg\.Address\) \{\r?\n(\s*))return errors\.New\("vless without TLS or other encryption is prohibited unless the server address is a private IP or domain"\)/;
const match = xrayConf.match(guard);
if (!match) {
  throw new Error('plaintext VLESS transport-security guard not found in ' + xrayConfPath);
}
const indent = match[2];
const replacement = [
  `${match[1]}/* bettercallakbar: keep legacy plaintext VLESS outbounds working in the bundled core. */`,
  `${indent}return nil`,
].join('\n');
xrayConf = xrayConf.replace(guard, () => replacement);
fs.writeFileSync(xrayConfPath, xrayConf, 'utf8');

const ssProtoPath = path.join(outDir, 'proxy', 'shadowsocks', 'protocol.go');
let ssProto = fs.readFileSync(ssProtoPath, 'utf8');
ssProto = replaceOrThrow(
  ssProto,
  `func EncodeUDPPacket(request *protocol.RequestHeader, payload []byte) (*buf.Buffer, error) {
	user := request.User
	account := user.Account.(*MemoryAccount)

	buffer := buf.New()
	ivLen := account.Cipher.IVSize()
	if ivLen > 0 {
		common.Must2(buffer.ReadFullFrom(rand.Reader, ivLen))
	}`,
  `func EncodeUDPPacket(request *protocol.RequestHeader, payload []byte) (*buf.Buffer, error) {
	user := request.User
	account := user.Account.(*MemoryAccount)

	ivLen := account.Cipher.IVSize()
	needed := int(ivLen) + 1 + 256 + 2 + len(payload) + 64
	var buffer *buf.Buffer
	if needed > buf.Size {
		buffer = buf.NewWithSize(int32(needed))
	} else {
		buffer = buf.New()
	}
	if ivLen > 0 {
		common.Must2(buffer.ReadFullFrom(rand.Reader, ivLen))
	}`,
  ssProtoPath,
);
fs.writeFileSync(ssProtoPath, ssProto, 'utf8');

const ssConfigPath = path.join(outDir, 'proxy', 'shadowsocks', 'config.go');
let ssConfig = fs.readFileSync(ssConfigPath, 'utf8');
ssConfig = replaceOrThrow(
  ssConfig,
  `func (c *AEADCipher) EncodePacket(key []byte, b *buf.Buffer) error {
	ivLen := c.IVSize()
	payloadLen := b.Len()
	auth := c.createAuthenticator(key, b.BytesTo(ivLen))

	b.Extend(int32(auth.Overhead()))
	_, err := auth.Seal(b.BytesTo(ivLen), b.BytesRange(ivLen, payloadLen))
	return err
}`,
  `func (c *AEADCipher) EncodePacket(key []byte, b *buf.Buffer) error {
	ivLen := c.IVSize()
	payloadLen := b.Len()
	auth := c.createAuthenticator(key, b.BytesTo(ivLen))
	overhead := int32(auth.Overhead())
	if overhead > b.Available() {
		/* Defensive: UDP payloads can exceed the default buffer capacity once
		   the AEAD tag is appended; grow instead of panicking on Extend. */
		nb := buf.NewWithSize(b.Len() + overhead)
		copy(nb.Extend(b.Len()), b.Bytes())
		old := *b
		*b = *nb
		old.Release()
	}
	b.Extend(overhead)
	_, err := auth.Seal(b.BytesTo(ivLen), b.BytesRange(ivLen, payloadLen))
	return err
}`,
  ssConfigPath,
);
fs.writeFileSync(ssConfigPath, ssConfig, 'utf8');

console.log('patched xray-core source ->', outDir);
console.log('patched files:');
console.log(' -', xrayConfPath);
console.log(' -', ssProtoPath);
console.log(' -', ssConfigPath);
