// Builds the server's rules for the browser, into public/solo. It uses Go, or Docker where Go is missing.
// Without either, the game is built without offline play, or not at all with SOLO_RULES=required.
import { execFileSync, spawnSync } from 'node:child_process';
import { copyFileSync, mkdirSync, readFileSync, renameSync, rmSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { gzipSync } from 'node:zlib';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const server = path.join(root, 'server');
const out = path.join(root, 'public', 'solo');
const image = readFileSync(path.join(root, 'Dockerfile'), 'utf8').match(/^FROM (golang:\S+)/m)[1];
const works = (cmd, args) => spawnSync(cmd, args, { stdio: 'ignore' }).status === 0;
const build = ['build', '-trimpath', '-ldflags=-s -w', '-o'];

rmSync(out, { recursive: true, force: true });
mkdirSync(out, { recursive: true });
const wasm = path.join(out, 'rules.wasm');
const loader = path.join(out, 'wasm_exec.js');
try {
  if (works('go', ['version'])) {
    const env = { ...process.env, GOOS: 'js', GOARCH: 'wasm' };
    execFileSync('go', [...build, wasm, './cmd/voidwright-solo'], { cwd: server, env, stdio: 'inherit' });
    const goroot = execFileSync('go', ['env', 'GOROOT'], { cwd: server, encoding: 'utf8' }).trim();
    copyFileSync(path.join(goroot, 'lib', 'wasm', 'wasm_exec.js'), loader);
  } else if (works('docker', ['info'])) {
    const script = `cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" /out/ && GOOS=js GOARCH=wasm go build -buildvcs=false -trimpath -ldflags='-s -w' -o /out/rules.wasm ./cmd/voidwright-solo && chown -R ${process.getuid?.() ?? 0}:${process.getgid?.() ?? 0} /out`;
    execFileSync('docker', ['run', '--rm', '-v', `${server}:/src:ro`, '-v', `${out}:/out`, '-w', '/src', image, 'sh', '-c', script], { stdio: 'inherit' });
  } else {
    throw new Error('neither Go nor Docker is available');
  }
  // Compressed here, because not every web server compresses it. Not named .gz: Android's build tools unpack those.
  writeFileSync(path.join(out, 'rules.bin'), gzipSync(readFileSync(wasm), { level: 9 }));
  rmSync(wasm);
  renameSync(loader, path.join(out, 'go.js'));
  console.log('Built the offline rules in public/solo.');
} catch (err) {
  rmSync(out, { recursive: true, force: true });
  if (process.env.SOLO_RULES === 'required') throw err;
  console.warn(`The game is built WITHOUT offline play: ${err.message}`);
}
