// frontend/scripts/check-import-boundaries.mjs
// Verifica que se cumplan las fronteras de importacion entre capas de Angular
import fs from 'fs';
import path from 'path';

const srcDir = path.resolve('src/app');

function walk(dir) {
  let results = [];
  const list = fs.readdirSync(dir);
  list.forEach(file => {
    file = path.resolve(dir, file);
    const stat = fs.statSync(file);
    if (stat && stat.isDirectory()) {
      results = results.concat(walk(file));
    } else if (file.endsWith('.ts')) {
      results.push(file);
    }
  });
  return results;
}

let hasError = false;
const files = walk(srcDir);

for (const file of files) {
  const content = fs.readFileSync(file, 'utf8');
  const relPath = path.relative(srcDir, file).replace(/\\/g, '/');

  // Regla 1: core no puede importar features ni layout
  if (relPath.startsWith('core/')) {
    if (content.includes('@features') || content.includes('@layout') || content.includes('../features') || content.includes('../layout')) {
      console.error(`ERROR: core no puede importar features ni layout en: ${relPath}`);
      hasError = true;
    }
  }

  // Regla 2: shared no puede importar core ni features
  if (relPath.startsWith('shared/')) {
    if (content.includes('@core') || content.includes('@features') || content.includes('../core') || content.includes('../features')) {
      console.error(`ERROR: shared no puede importar core ni features en: ${relPath}`);
      hasError = true;
    }
  }

  // Regla 3: features no pueden importar otras features
  if (relPath.startsWith('features/')) {
    const featureName = relPath.split('/')[1];
    const lines = content.split('\n');
    for (const line of lines) {
      if (line.includes('import ') && line.includes('@features/') && !line.includes(`@features/${featureName}`)) {
        console.error(`ERROR: feature '${featureName}' no puede importar otra feature en: ${relPath} (linea: ${line.trim()})`);
        hasError = true;
      }
    }
  }
}

if (hasError) {
  process.exit(1);
} else {
  console.log('✓ Fronteras de importacion en frontend verificadas exitosamente.');
}
