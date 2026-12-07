// Запуск: node server/browsertest/mermaid-copy.mjs /путь/к/puppeteer-core.js [путь/к/chrome]
import { isDeepStrictEqual } from 'node:util';
import { pathToFileURL, fileURLToPath } from 'node:url';
import { createServer } from 'node:http';
import { readFile } from 'node:fs/promises';
import { extname, resolve } from 'node:path';
const { default: puppeteer } = await import(pathToFileURL(process.argv[2]).href);
const chrome = process.argv[3] || process.env.CHROME_PATH || ({
  win32: 'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe',
  darwin: '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
  linux: '/usr/bin/google-chrome',
}[process.platform]);
const webRoot = fileURLToPath(new URL('../web/', import.meta.url));
const mime = { '.html': 'text/html; charset=utf-8', '.js': 'text/javascript; charset=utf-8', '.css': 'text/css; charset=utf-8', '.svg': 'image/svg+xml' };
const staticServer = createServer(async (req, res) => {
  try {
    const pathname = decodeURIComponent(new URL(req.url, 'http://localhost').pathname);
    if (pathname === '/api/reviews') {
      res.writeHead(200, { 'content-type': 'application/json' });
      res.end('[]');
      return;
    }
    if (pathname.startsWith('/api/')) {
      res.writeHead(404, { 'content-type': 'application/json' });
      res.end('{"error":"static-fixture"}');
      return;
    }
    const relative = pathname === '/' ? 'index.html' : pathname.startsWith('/web/') ? pathname.slice(5) : '';
    const file = resolve(webRoot, relative);
    if (!relative || !file.startsWith(resolve(webRoot))) throw Error('not found');
    res.writeHead(200, { 'content-type': mime[extname(file)] || 'application/octet-stream' });
    res.end(await readFile(file));
  } catch {
    res.writeHead(404);
    res.end();
  }
});
await new Promise(resolveListen => staticServer.listen(0, '127.0.0.1', resolveListen));
const origin = `http://127.0.0.1:${staticServer.address().port}`;
let browser;
const failures = [];
const brief = value => {
  const text = JSON.stringify(value);
  return text.length > 500 ? text.slice(0, 500) + '…' : text;
};
const check = (name, actual, expected) => {
  if (isDeepStrictEqual(actual, expected)) {
    console.log('OK', name, brief(actual));
    return;
  }
  failures.push(name);
  console.error('FAIL', name, '\n actual  ', brief(actual), '\n expected', brief(expected));
};
try {
  browser = await puppeteer.launch({ executablePath: chrome, headless: true, defaultViewport: { width: 1440, height: 1000 } });
  await browser.defaultBrowserContext().overridePermissions(origin, ['clipboard-read', 'clipboard-write', 'clipboard-sanitized-write']);
  const page = await browser.newPage();
  await page.goto(origin);
  await page.evaluate(async () => {
    const { renderDoc, renderCode } = await import('/web/js/view.js');
    const { renderDiagrams } = await import('/web/js/diagrams.js');
    const { selectionText } = await import('/web/js/selection.js');
    const L = (n, text) => ({ n, text });
    const unchangedSource = [
      'flowchart LR',
      'A[Запрос] --> B{Проверка}',
      'B -->|Да| C[Готово]',
      'B -->|Нет| D[Повторить]',
    ];
    const oldSource = [
      'stateDiagram-v2',
      'direction LR',
      'free: Свободен',
      'busy: Занят',
      '[*] --> free',
      'free --> busy: запрос',
      'busy --> free: ответ',
    ];
    const newSource = oldSource.map(line => line.replace('ответ', 'готово'));
    const markdown = source => ['```mermaid', ...source, '```'];
    const oldLines = markdown(oldSource);
    const newLines = markdown(newSource);
    const unchangedLines = markdown(unchangedSource);
    const unchangedText = unchangedLines.join('\n');
    const oldText = oldLines.join('\n');
    const newText = newLines.join('\n');
    const root = document.createElement('div');
    root.id = 'mermaid-copy-test';
    root.style = 'position:fixed;inset:0;overflow:auto;z-index:100;background:var(--bg)';
    root.innerHTML = '<div class="page">'
      + renderDoc([{ kind: 'same', old: unchangedLines.map((line, i) => L(i + 1, line)), new: unchangedLines.map((line, i) => L(i + 1, line)) }], unchangedText, unchangedText)
      + renderDoc([{ kind: 'deleted', old: oldLines.map((line, i) => L(i + 1, line)) }, { kind: 'added', new: newLines.map((line, i) => L(i + 1, line)) }], oldText, newText, { cols: 1, words: { changed: 'изменено' } })
      + renderDoc([{ kind: 'deleted', old: oldLines.map((line, i) => L(i + 1, line)) }, { kind: 'added', new: newLines.map((line, i) => L(i + 1, line)) }], oldText, newText, { cols: 2, words: { changed: 'изменено' } })
      + '</div><div id="ordinary-copy"></div><textarea id="paste-target"></textarea>';
    document.body.append(root);
    const articles = root.querySelectorAll('.page > .doc');
    const unchangedDiagram = articles[0].querySelector('.diagram');
    const changedDiagram = articles[1].querySelector('.diagram');
    const twoDiagrams = root.querySelector('.page > .two').querySelectorAll('.diagram');
    const firstText = el => {
      const walker = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
      return walker.nextNode();
    };
    const lastText = el => {
      const walker = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
      let node, last;
      while ((node = walker.nextNode())) last = node;
      return last;
    };
    const pointAt = (el, offset) => {
      const walker = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
      let node;
      while ((node = walker.nextNode())) {
        if (offset <= node.nodeValue.length) return [node, offset];
        offset -= node.nodeValue.length;
      }
      throw Error('point outside line');
    };
    const sourceLines = diagram => [...diagram.querySelectorAll('details pre .cl[data-p]')];
    const sideLines = (diagram, side) => sourceLines(diagram).filter(line => line.dataset.p.startsWith(side));
    const rangeLines = lines => {
      const range = document.createRange();
      const first = firstText(lines[0]);
      const last = lastText(lines.at(-1));
      range.setStart(first, 0);
      range.setEnd(last, last.nodeValue.length);
      return range;
    };
    const ordinaryLines = ['const first = 1;', 'const second = 2;', 'return first + second;'];
    document.querySelector('#ordinary-copy').innerHTML = renderCode(
      [{ kind: 'same', old: ordinaryLines.map((line, i) => L(i + 1, line)), new: ordinaryLines.map((line, i) => L(i + 1, line)) }],
      { oldText: ordinaryLines.join('\n'), newText: ordinaryLines.join('\n'), lang: 'js' },
    );
    const ordinary = [...document.querySelectorAll('#ordinary-copy .tx[data-p]')];
    const scenarios = {
      'неизменённая схема: полный исходник': () => [selectionText(rangeLines(sideLines(unchangedDiagram, 'n'))), unchangedSource.join('\n')],
      'неизменённая схема: часть трёх строк': () => {
        const lines = sideLines(unchangedDiagram, 'n');
        const range = document.createRange();
        range.setStart(...pointAt(lines[0], 2));
        range.setEnd(...pointAt(lines[2], unchangedSource[2].length - 1));
        return [selectionText(range), unchangedSource[0].slice(2) + '\n' + unchangedSource[1] + '\n' + unchangedSource[2].slice(0, -1)];
      },
      'одна колонка: только текущая версия': () => {
        const range = document.createRange();
        range.selectNodeContents(changedDiagram.querySelector('details pre'));
        return [selectionText(range), newSource.join('\n')];
      },
      'две колонки: только текущая сторона': () => [selectionText(rangeLines(sideLines(twoDiagrams[1], 'n'))), newSource.join('\n')],
      'две колонки: только исходная сторона': () => [selectionText(rangeLines(sideLines(twoDiagrams[0], 'o'))), oldSource.join('\n')],
      'весь блок: только текущий исходник': () => {
        const range = document.createRange();
        range.selectNodeContents(changedDiagram);
        return [selectionText(range), newSource.join('\n')];
      },
      'обычный код: прежнее многострочное копирование': () => [selectionText(rangeLines(ordinary)), ordinaryLines.join('\n')],
    };
    window.mermaidCopyTest = { scenarios, unchangedSource, unchangedDiagram, selectionText, rangeLines, sideLines };
    renderDiagrams(root);
  });
  await page.waitForFunction(() => document.querySelectorAll('#mermaid-copy-test .diagram-canvas svg').length === 4, { timeout: 15000 });
  for (const name of await page.evaluate(() => Object.keys(window.mermaidCopyTest.scenarios))) {
    const [actual, expected] = await page.evaluate(name => window.mermaidCopyTest.scenarios[name](), name);
    check(name, actual, expected);
  }
  const copied = await page.evaluate(async () => {
    const t = window.mermaidCopyTest;
    const text = t.selectionText(t.rangeLines(t.sideLines(t.unchangedDiagram, 'n')));
    await navigator.clipboard.writeText(text);
    return navigator.clipboard.readText();
  });
  check('системный буфер: нет литеральных \\n', copied.includes('\\n'), false);
  check('системный буфер: строки после чтения', copied.split(/\r\n|\n|\r/), await page.evaluate(() => window.mermaidCopyTest.unchangedSource));
  await page.focus('#paste-target');
  await page.keyboard.down('Control');
  await page.keyboard.press('v');
  await page.keyboard.up('Control');
  const pasted = await page.$eval('#paste-target', el => el.value);
  check('реальная вставка: многострочный текст', pasted, await page.evaluate(() => window.mermaidCopyTest.unchangedSource.join('\n')));
  if (failures.length) throw Error(`Не прошли сценарии: ${failures.join('; ')}`);
} finally {
  if (browser) await browser.close();
  await new Promise(resolveClose => staticServer.close(resolveClose));
}
