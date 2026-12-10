// The Share dialog of the module and layout views (ui/02, US-4.5, rule 104):
// a preview of the SVG picture, the page's and the picture's addresses, an
// embed snippet, each with Copy, and Open picture.

import { h } from '../core/dom.js';
import { t } from '../core/i18n.js';
import { pictureUrl } from '../render/svg-picture.js';
import { dialogId, openDialog } from './dialog.js';
import { icon } from './icons.js';
import { showToast } from './toast.js';

// For the embed snippet, which the member pastes into HTML elsewhere.
const htmlAttr = (s) => s.replace(/&/g, '&amp;').replace(/"/g, '&quot;').replace(/</g, '&lt;').replace(/>/g, '&gt;');

function copyField(label, value) {
  const id = dialogId('share-field');
  const multiline = value.length > 80;
  const input = multiline
    ? h('textarea', { id, class: 'input share-value', readOnly: true, rows: 3, value })
    : h('input', { id, class: 'input share-value', type: 'text', readOnly: true, value });
  input.addEventListener('focus', () => input.select());
  const btn = h('button', { type: 'button', class: 'btn btn-secondary' }, icon('copy', 18), t('share.copy'));
  btn.addEventListener('click', async () => {
    try {
      await navigator.clipboard.writeText(value);
      showToast(t('share.copied'));
    } catch {
      input.focus(); // selected, ready to copy by hand
    }
  });
  return h('div', { class: 'field' },
    h('label', { for: id }, label),
    h('div', { class: 'share-row' }, input, btn),
  );
}

// item: { kind: 'module' | 'layout', id, name, visibility }
export function openShareDialog(item) {
  const page = `${location.origin}/${item.kind === 'layout' ? 'l' : 'm'}/${encodeURIComponent(item.id)}`;
  const svg = location.origin + pictureUrl(item.kind, item.id);
  const embed = `<a href="${htmlAttr(page)}"><img src="${htmlAttr(svg)}" alt="${htmlAttr(item.name)}"></a>`;
  const titleId = dialogId('share-title');
  const closeBtn = h('button', { type: 'button', class: 'btn btn-secondary btn-lg' }, t('common.close'));
  const d = openDialog(
    h('div', { class: 'modal-body share' },
      h('h2', { id: titleId }, t('share.title', { name: item.name })),
      h('div', { class: 'share-preview' }, h('img', { src: svg, alt: item.name })),
      item.visibility !== 'public' ? h('p', { class: 'share-note' }, icon('lock', 16), t('share.hiddenNote')) : null,
      copyField(t('share.pageLink'), page),
      copyField(t('share.pictureLink'), svg),
      copyField(t('share.embed'), embed),
      h('div', { class: 'actions-split' },
        h('a', { href: svg, target: '_blank', rel: 'noopener', class: 'btn btn-secondary btn-lg' }, icon('external', 18), t('share.openPicture')),
        closeBtn,
      ),
    ),
    { labelledBy: titleId },
  );
  closeBtn.addEventListener('click', () => d.close('close'));
  closeBtn.focus();
  return d.closed;
}

// The Share button of a view's head.
export function shareButton(item) {
  const btn = h('button', { type: 'button', class: 'btn btn-secondary btn-lg' }, icon('share', 18), t('share.button'));
  btn.addEventListener('click', () => openShareDialog(item));
  return btn;
}
