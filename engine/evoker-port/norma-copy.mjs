import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { chmodSync, cpSync, readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

// These are the complete file digests for the pinned Norma v0.4.4 dependency.
// A successful patch process alone is not evidence that it changed the file.
const before = '6dc509ea901b6ee4cd366d39c7082d6f574d9a254ef1b53a0e8d04559a2ddf12';
const after = '040a8d2579018e6e4d3bd816f2f9bcce496409ca236736c457d443ec6415c7e7';
const digest = (file) => createHash('sha256').update(readFileSync(file)).digest('hex');
const patch = fileURLToPath(new URL('./patches/norma-small-context.patch', import.meta.url));

export function verifyNorma(target) {
  if (digest(join(target, 'evoker-norma/compaction/compaction.go')) !== after)
    throw Error('Norma compaction patch missing or unexpected output');
}

export function prepareNorma(cache, target) {
  const copy = join(target, 'evoker-norma');
  const file = join(copy, 'compaction/compaction.go');
  cpSync(cache, copy, { recursive: true, force: false, errorOnExist: true });
  if (digest(file) !== before) throw Error('Unexpected Norma compaction input');
  // macOS needs write permission in the containing directory for atomic replacement.
  chmodSync(dirname(file), 0o755);
  chmodSync(file, 0o644);
  execFileSync('git', ['apply', '--directory=evoker-norma', patch], { cwd: target });
  verifyNorma(target);
}
