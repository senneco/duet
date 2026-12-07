// Запуск с position-fixture.go и playwright-core.
import assert from 'node:assert/strict';

const { chromium } = await import(process.argv[2]);
const browser = await chromium.launch({
  executablePath: '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
  headless: true,
});

try {
  const page = await browser.newPage({ viewport: { width: 1200, height: 720 } });
  page.setDefaultTimeout(5000);
  await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);
  const url = 'http://127.0.0.1:4882';
  await page.goto(url + '/fixture?pending=1');
  const review = JSON.parse(await page.locator('body').innerText());
  await page.goto(url + '/r/' + review.id);
  await page.locator('#sc [data-p]:visible').first().waitFor();
  const copy = async () => {
    await page.keyboard.press('Control+c');
    return page.evaluate(() => navigator.clipboard.readText());
  };
  const drag = async (from, to) => {
    await page.mouse.move(from.x, from.y);
    await page.mouse.down();
    await page.mouse.move(to.x, to.y, { steps: 6 });
    await page.mouse.up();
  };
  const point = async (selector) => {
    const box = await page.locator(selector).boundingBox();
    return { x: box.x + 14, y: box.y + box.height / 2 };
  };

  await page.evaluate(() => {
    const sc = document.querySelector('#sc');
    const rows = Array.from({ length: 80 }, (_, i) =>
      `<p><span data-p="n${i}.0">Строка ${i} тестового документа</span></p>`);
    rows.splice(4, 0, '<aside class="cc"><span data-p="n4.0">КАРТОЧКА КОММЕНТАРИЯ</span></aside>');
    rows.splice(7, 0, '<div class="was"><span data-p="o7.0">СКРЫТЫЙ ТЕКСТ</span></div>');
    sc.innerHTML = '<div class="doc">' + rows.join('') + '</div>';
    sc.scrollTop = 0;
  });
  const doc = '#sc p [data-p';
  await drag(await point(doc + '="n1.0"]'), await point(doc + '="n3.0"]'));
  const line = (n) => page.locator(doc + `="n${n}.0"]`);
  await line(22).click({ modifiers: ['Shift'], position: { x: 14, y: 8 } });
  const extended = await copy();
  assert.match(extended, /Строка 21/);
  assert.doesNotMatch(extended, /КАРТОЧКА|СКРЫТЫЙ/);
  await line(7).click({ modifiers: ['Shift'], position: { x: 14, y: 8 } });
  assert.match(await copy(), /Строка 6/);
  assert.doesNotMatch(await copy(), /Строка 8/);
  await line(0).click({ modifiers: ['Shift'], position: { x: 14, y: 8 } });
  assert.match(await copy(), /тестового документа/);
  assert.doesNotMatch(await copy(), /Строка 2/);

  await page.keyboard.press('Escape');
  await line(1).scrollIntoViewIfNeeded();
  const start = await point(doc + '="n1.0"]');
  const area = await page.locator('#sc').boundingBox();
  const before = await page.locator('#sc').evaluate((sc) => sc.scrollTop);
  await page.mouse.move(start.x, start.y);
  await page.mouse.down();
  await page.mouse.move(start.x, area.y + area.height - 2);
  await page.waitForFunction((top) => document.querySelector('#sc').scrollTop > top + 120, before);
  await page.mouse.up();
  const stopped = await page.locator('#sc').evaluate((sc) => sc.scrollTop);
  await page.waitForTimeout(150);
  assert.equal(await page.locator('#sc').evaluate((sc) => sc.scrollTop), stopped);
  assert.match(await copy(), /Строка 10/);

  await page.keyboard.press('Escape');
  await page.evaluate(() => {
    const sc = document.querySelector('#sc');
    sc.innerHTML = '<div class="code2">' + Array.from({ length: 45 }, (_, i) =>
      `<div class="rr"><span class="no">${i}</span><span class="tx" data-p="o${i}.0">Слева ${i}</span><span class="no r2">${i}</span><span class="tx" data-p="n${i}.0">Справа ${i}</span></div>`).join('') + '</div>';
    sc.scrollTop = 0;
  });
  await drag(await point('[data-p="n1.0"]'), await point('[data-p="n3.0"]'));
  const right = await copy();
  await page.locator('[data-p="o30.0"]').click({ modifiers: ['Shift'], position: { x: 14, y: 8 } });
  assert.equal(await copy(), right);
  await page.locator('[data-p="n30.0"]').click({ modifiers: ['Shift'], position: { x: 14, y: 8 } });
  assert.match(await copy(), /Справа 29/);
  assert.doesNotMatch(await copy(), /Слева/);
  await page.reload();
  await page.locator('[data-act="response"]:visible').first().click();
  await page.locator('#sc').getByText('Новый текст.', { exact: true }).waitFor();
  const firstText = page.locator('#sc').getByText('Новый текст.', { exact: true });
  const firstBox = await firstText.boundingBox();
  await drag({ x: firstBox.x + 5, y: firstBox.y + 8 }, { x: firstBox.x + 40, y: firstBox.y + 8 });
  await page.locator('#sc').getByText('Текст раздела 12 для проверки места чтения.', { exact: true })
    .click({ modifiers: ['Shift'], position: { x: 20, y: 8 } });
  assert.match(await copy(), /Текст раздела 11/);
  await page.keyboard.press('g');
  await page.keyboard.press('c');
  await page.locator('#ced textarea').waitFor();

} finally {
  await browser.close();
}
