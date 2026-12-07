// Границы слова считаются по тексту блока, в том числе через встроенную разметку.
export function wordRange(point) {
  const [node, offset] = point;
  const el = node.nodeType === 3 ? node.parentElement : node;
  const block = el.closest('p, li, h1, h2, h3, h4, h5, h6, td, th, pre, .cl, .tx') || el.closest('[data-p]');
  if (!block) return null;
  const nodes = [];
  const walk = document.createTreeWalker(block, NodeFilter.SHOW_TEXT);
  let text = '', at = -1, n;
  while ((n = walk.nextNode())) {
    if (!n.parentElement.closest('[data-p]') || n.parentElement.closest('.cc, .ced')) continue;
    if (n === node) at = text.length + offset;
    nodes.push({ node: n, start: text.length });
    text += n.nodeValue;
  }
  if (at < 0 || !text.length) return null;
  const segments = [...new Intl.Segmenter(undefined, { granularity: 'word' }).segment(text)];
  const hit = segments.find(s => at >= s.index && at < s.index + s.segment.length) || segments.at(-1);
  const start = hit.index, end = start + hit.segment.length;
  const a = nodes.find(x => start < x.start + x.node.length);
  const b = nodes.find(x => end <= x.start + x.node.length);
  const r = document.createRange();
  r.setStart(a.node, start - a.start);
  r.setEnd(b.node, end - b.start);
  return r;
}

export function extendWords(anchor, word) {
  const r = anchor.cloneRange();
  if (word.compareBoundaryPoints(Range.START_TO_START, anchor) < 0) r.setStart(word.startContainer, word.startOffset);
  if (word.compareBoundaryPoints(Range.END_TO_END, anchor) > 0) r.setEnd(word.endContainer, word.endOffset);
  return r;
}

// Общий DOM Range захватывает номера строк, обе колонки и служебные части Mermaid.
// Для подсветки и копирования берём только текст нужных ячеек и строк исходника.
function selectionSide(el, diagram) {
  const selectedLine = el.closest('[data-p]');
  if (selectedLine) return selectedLine.dataset.p[0];
  if (!diagram) return null;
  if (!el.closest('.two')) return 'n';
  const diagramLine = diagram.querySelector('details [data-p]');
  return diagramLine?.dataset.p[0];
}

export function selectionRanges(range) {
  const el = range.startContainer.nodeType === 3 ? range.startContainer.parentElement : range.startContainer;
  const diagram = el.closest('.diagram');
  const root = el.closest('.two, .code2, .code') || diagram || el.closest('.doc');
  const side = selectionSide(el, diagram);
  if (!root || !side) return [range];
  const out = [];
  const selector = root.matches('.doc') ? '[data-p]' : root.matches('.code') ? '.tx[data-p]' : `[data-p^="${side}"]`;
  for (const span of root.querySelectorAll(selector)) {
    if (!range.intersectsNode(span) || span.closest('.cc-slot, .cc, .ced, .was:not(.open)')) continue;
    const walk = document.createTreeWalker(span, NodeFilter.SHOW_TEXT);
    let node;
    while ((node = walk.nextNode())) {
      if (node.parentElement.closest('[data-p]') !== span) continue;
      const r = document.createRange(); r.selectNodeContents(node);
      if (r.compareBoundaryPoints(Range.END_TO_START, range) >= 0 || r.compareBoundaryPoints(Range.START_TO_END, range) <= 0) continue;
      if (r.compareBoundaryPoints(Range.START_TO_START, range) < 0) r.setStart(range.startContainer, range.startOffset);
      if (r.compareBoundaryPoints(Range.END_TO_END, range) > 0) r.setEnd(range.endContainer, range.endOffset);
      if (!r.collapsed) out.push(r);
    }
  }
  return out;
}

export function selectionText(range) {
  const ranges = selectionRanges(range);
  if (ranges.length === 1 && ranges[0] === range) return range.toString();
  let text = '', last;
  for (const r of ranges) {
    const line = r.startContainer.parentElement.closest('[data-p]').dataset.p.split('.')[0];
    if (last !== undefined && line !== last) text += '\n';
    text += r.toString(); last = line;
  }
  return text;
}
