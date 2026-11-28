import { copyFile, mkdir, readdir } from 'node:fs/promises';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const source = resolve(here, '../../assets/brand');
const destination = resolve(here, '../public/brand');

await mkdir(destination, { recursive: true });
const files = (await readdir(source)).filter((name) => name.endsWith('.svg'));
for (const file of files) {
  await copyFile(join(source, file), join(destination, file));
}
console.log(`synced ${files.length} brand assets`);
