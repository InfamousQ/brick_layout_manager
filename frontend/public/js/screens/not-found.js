import { h } from '../core/dom.js';
import { t } from '../core/i18n.js';

export function mount(root) {
  root.append(
    h('h1', {}, t('common.pageNotFound')),
    h('p', {}, h('a', { href: '/gallery' }, t('common.browseModules'))),
  );
}
