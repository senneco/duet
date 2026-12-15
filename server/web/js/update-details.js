import { esc } from './util.js';

export function updateDetails(id, words, post) {
  const dialog = document.createElement('dialog');
  dialog.className = 'update-details';
  dialog.setAttribute('aria-labelledby', 'update-title');
  dialog.addEventListener('keydown', e => e.stopPropagation());
  document.body.append(dialog);
  let confirming, previous, attempt;

  function reason(kind) {
    return ({
      agent: words('Дождитесь завершения работы агента.', 'Wait for the agent to finish.'),
      comments: words('Дождитесь обработки отправленных комментариев.', 'Wait for sent comments to be processed.'),
      editor: words('Сохраните правку или отмените редактирование.', 'Save or cancel your edit.'),
      draft: words('Сохраните или отмените черновик комментария.', 'Save or discard the comment draft.'),
      response: words('Закройте окно ответа. Принимать ответ не нужно.', 'Close the response view. You can leave the response pending.'),
    })[kind];
  }
  function row(item) {
    const title = esc(item.title || item.review || words('Список ревью', 'Reviews'));
    const link = item.review && !item.id
      ? `<a href="/r/${encodeURIComponent(item.review)}" target="_blank" rel="noopener">${title} ↗</a>` : title;
    const file = item.file ? ' · ' + esc(item.file) : '';
    if (item.kind) return `<section><strong>${link}</strong><p>${reason(item.kind)}</p></section>`;
    const where = item.id === id ? words('Эта вкладка', 'This tab') : words('Другая вкладка', 'Another tab');
    const seen = new Date(item.seen).toLocaleString(words('ru-RU', 'en-US'), {dateStyle:'short', timeStyle:'short'});
    const status = item.silent
      ? words(`Вкладка не отвечает. Последняя связь — ${seen}.`, `Tab unresponsive. Last seen ${seen}.`)
      : where;
    const actions = (item.reasons || []).map(reason).join(' ');
    const hint = item.silent
      ? words('Откройте исходную вкладку, если она ещё открыта.', 'Return to the original tab if it is still open.')
      : item.id === id ? '' : words('Вернитесь в исходную вкладку.', 'Return to the original tab.');
    const lastKnown = {
      draft: words('Во вкладке был черновик комментария.', 'The tab had a comment draft.'),
      editor: words('Был открыт редактор.', 'The editor was open.'),
      response: words('Было открыто окно ответа.', 'The response view was open.'),
    };
    const last = (item.silent ? (item.reasons || []).map(k => lastKnown[k]).join(' ') : actions) ||
      (item.wasReady ? words('Вкладка была готова. Через минуту после последней связи ожидание закончится.', 'The tab was ready. Waiting ends one minute after last contact.') : words('Состояние вкладки неизвестно.', 'Tab status unknown.'));
    let control = '';
    if (item.canSkip) {
      control = confirming?.id === item.id
        ? `<p class="risk">${words('Несохранённый текст в этой вкладке может быть потерян.', 'Unsaved text in this tab may be lost.')}</p>
           <button class="btn err" data-update="force">${words('Обновить принудительно', 'Force update')}</button>
           <button class="btn2" data-update="back">${words('Отмена', 'Cancel')}</button>`
        : `<button class="btn2" data-update="confirm" data-tab="${esc(item.id)}">${words('Обновить без этой вкладки', 'Update without this tab')}</button>`;
    }
    return `<section><strong>${link}${file}</strong><small>${status}</small><p>${item.silent ? last + " " + hint : hint + " " + last}</p>${control}</section>`;
  }
  function render(state, issues, open = false) {
    if (!open && !dialog.open) return;
    if (!['waiting', 'error'].includes(state.phase)) { dialog.close(); return; }
    const tabs = issues?.tabs || [];
    const reviews = (issues?.reviews || []).filter(r => r.kind !== 'editor' ||
      !tabs.some(t => t.review === r.review && t.reasons?.includes('editor')));
    if (attempt !== issues?.attempt || !tabs.some(t => t.id === confirming?.id && t.seen === confirming.seen && t.canSkip)) confirming = null;
    attempt = issues?.attempt;
    const rows = [...tabs, ...reviews].map(row).join('');
    const content = state.phase === 'error' ? `<section>${esc(state.message || words('Нет связи с сервером duet.', 'Cannot reach the duet server.'))}</section>`
      : rows || '<section>' + words('Проверяем готовность…', 'Checking readiness…') + '</section>';
    const html = `<h2 id="update-title">${words('Обновление duet', 'Duet update')} ${esc(state.version || '')}</h2>
      <div>${content}</div><footer><button class="btn" data-update="close">${words('Закрыть', 'Close')}</button></footer>`;
    if (previous !== html) { dialog.innerHTML = html; previous = html; }
    if (open && !dialog.open) dialog.showModal();
  }
  dialog.onclose = () => { confirming = null; };
  async function click(button, state, issues) {
    switch (button.dataset.update) {
      case 'close': dialog.close(); return;
      case 'confirm': confirming = issues?.tabs?.find(t => t.id === button.dataset.tab); break;
      case 'back': confirming = null; break;
      case 'force': {
        const tab = issues?.tabs?.find(t => t.id === confirming?.id && t.seen === confirming.seen && t.canSkip);
        if (tab && attempt === issues.attempt) await post('skip', { attempt, id: tab.id, seen: tab.seen });
        confirming = null;
        break;
      }
    }
    render(state, issues, true);
  }
  return { render, click };
}
