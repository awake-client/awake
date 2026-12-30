/**
 * Keeps the catalogues of src/translations in step with the texts of the
 * application, and checks them.
 *
 *   npm run translations            adds the new texts, empty, and drops the old ones
 *   npm run translations -- --check fails when a catalogue is not up to date
 *
 * The English text is the key of each translation. Texts come from the `i18n`
 * attributes of the templates, which the Angular compiler lists, and from the
 * literals given to `translate`, as a function or as a pipe.
 */
import { MessageExtractor } from '@angular/localize/tools';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join, relative, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import ts from 'typescript';

const LANGUAGES = ['fr', 'es', 'zh', 'ar', 'ru'];
const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const catalogueOf = (language) => join(root, 'src', 'translations', `${language}.json`);

function filesIn(folder, extension) {
  return readdirSync(folder, { recursive: true, encoding: 'utf8' })
    .filter((file) => file.endsWith(extension) && !file.endsWith(`.spec${extension}`))
    .map((file) => join(folder, file))
    .sort();
}

/** The texts of the `i18n` attributes, in the form the compiled code looks up. */
function templateTexts(compiled) {
  const logger = { level: 0, debug() {}, info() {}, warn: console.warn, error: console.error };
  const fileSystem = {
    resolve,
    relative,
    dirname,
    exists: () => false,
    readFile: (path) => readFileSync(path, 'utf8'),
  };
  const extractor = new MessageExtractor(fileSystem, logger, {
    basePath: compiled,
    useSourceMaps: false,
  });
  return filesIn(compiled, '.js').flatMap((file) =>
    extractor.extractMessages(relative(compiled, file)).map((message) => message.text),
  );
}

/** The literals given to `translate(…)`, compiled pipes included. */
function translatedLiterals(compiled) {
  const texts = [];
  for (const file of filesIn(compiled, '.js')) {
    const source = ts.createSourceFile(file, readFileSync(file, 'utf8'), ts.ScriptTarget.Latest);
    const pipes = new Set();
    const collect = (node, visitor) => {
      visitor(node);
      ts.forEachChild(node, (child) => collect(child, visitor));
    };
    // ɵɵpipe(slot, "translate") names the pipe; ɵɵpipeBind…(slot, …, text) uses it.
    collect(source, (node) => {
      if (!ts.isCallExpression(node)) {
        return;
      }
      const name = calledName(node);
      const [slot, pipe] = node.arguments;
      if (name === 'ɵɵpipe' && ts.isStringLiteral(pipe) && pipe.text === 'translate') {
        pipes.add(slot.text);
      }
    });
    collect(source, (node) => {
      if (!ts.isCallExpression(node)) {
        return;
      }
      const name = calledName(node);
      const text =
        name === 'translate'
          ? node.arguments[0]
          : /^ɵɵpipeBind[12]$/.test(name) && pipes.has(node.arguments[0].text)
            ? node.arguments[2]
            : null;
      if (text && ts.isStringLiteralLike(text)) {
        texts.push(text.text);
      }
    });
  }
  return texts;
}

function calledName(call) {
  // ɵɵpipe(…)(…) chains return the instruction itself.
  let callee = call.expression;
  while (ts.isCallExpression(callee)) {
    callee = callee.expression;
  }
  return ts.isPropertyAccessExpression(callee) ? callee.name.text : (callee.text ?? '');
}

/**
 * The placeholders of a text; `{$NAME}` in templates, `{name}` elsewhere. The
 * forms of a plural, such as `=0 {Import}`, are not placeholders.
 */
function placeholders(text) {
  return [
    ...new Set(text.match(/(?<!(?:=\d+|\b(?:zero|one|two|few|many|other)) )\{\$?\w+\}/g) ?? []),
  ]
    .sort()
    .join(' ');
}

/** What is wrong with a translation, or an empty text. */
function problem(text, translation, language) {
  if (!translation) {
    return 'not translated';
  }
  if (placeholders(text) !== placeholders(translation)) {
    return `placeholders differ: ${placeholders(text)} / ${placeholders(translation)}`;
  }
  const plural = /^\{\w+, plural, /;
  if (plural.test(text) !== plural.test(translation)) {
    return 'one is a plural, not the other';
  }
  if (plural.test(text)) {
    // "many" is for the millions in French and Spanish, and for fractions in others.
    const categories = new Intl.PluralRules(language).resolvedOptions().pluralCategories;
    const needed = ['fr', 'es'].includes(language) ? ['other'] : categories;
    const missing = needed.filter((category) => !translation.includes(` ${category} {`));
    if (missing.length > 0) {
      return `plural forms missing: ${missing.join(', ')}`;
    }
  }
  return '';
}

const compiled = mkdtempSync(join(tmpdir(), 'awake-translations-'));
let texts;
try {
  const compiler = join(root, 'node_modules', '@angular', 'compiler-cli', 'bundles', 'src', 'bin');
  execFileSync(
    process.execPath,
    [join(compiler, 'ngc.js'), '-p', 'tsconfig.app.json', '--outDir', compiled],
    {
      cwd: root,
      stdio: 'inherit',
    },
  );
  texts = [...new Set([...templateTexts(compiled), ...translatedLiterals(compiled)])];
} finally {
  rmSync(compiled, { recursive: true });
}

const checking = process.argv.includes('--check');
let problems = 0;
for (const language of LANGUAGES) {
  const path = catalogueOf(language);
  const catalogue = JSON.parse(readFileSync(path, 'utf8'));
  for (const text of texts) {
    const found = problem(text, catalogue[text], language);
    if (found) {
      problems++;
      console.log(`${language}: ${JSON.stringify(text)}: ${found}`);
    }
  }
  const known = new Set(texts);
  const obsolete = Object.keys(catalogue).filter((text) => !known.has(text));
  if (checking) {
    problems += obsolete.length;
    obsolete.forEach((text) => console.log(`${language}: ${JSON.stringify(text)}: no longer used`));
  } else {
    const updated = Object.fromEntries(texts.map((text) => [text, catalogue[text] ?? '']));
    writeFileSync(path, `${JSON.stringify(updated, null, 2)}\n`);
  }
}
console.log(`${texts.length} texts, ${problems} problems in ${LANGUAGES.length} languages.`);
process.exitCode = checking && problems > 0 ? 1 : 0;
