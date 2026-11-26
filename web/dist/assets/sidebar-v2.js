const root = document.documentElement;
root.dataset.navInput = 'pointer';
document.addEventListener('pointerdown', () => { root.dataset.navInput = 'pointer'; }, true);
document.addEventListener('keydown', event => {
  if (['Tab', 'ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) root.dataset.navInput = 'keyboard';
}, true);
const mobile = matchMedia('(max-width: 730px)');
let mode = 'expanded';
try { mode = localStorage.getItem('peak-sidebar') || mode; } catch {}
if (!['expanded', 'collapsed', 'hidden'].includes(mode)) mode = 'expanded';
let opened = false, previousFocus, panel, collapseButton, hideButton;
const icons = {
  collapse: '<path d="M14 6l-6 6 6 6"/>', expand: '<path d="M10 6l6 6-6 6"/>',
  hide: '<rect x="3" y="4" width="18" height="16" rx="3"/><path d="M9 4v16"/>',
  menu: '<path d="M4 6h16M4 12h16M4 18h16"/>', close: '<path d="M6 6l12 12M18 6L6 18"/>'
};
const icon = name => `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${icons[name]}</svg>`;
const handle = document.createElement('button');
handle.className = 'sidebar-handle'; handle.type = 'button'; handle.setAttribute('aria-controls', 'workflow-sidebar');
const backdrop = document.createElement('button');
backdrop.className = 'sidebar-backdrop'; backdrop.type = 'button'; backdrop.tabIndex = -1;
backdrop.setAttribute('aria-label', 'Close navigation');
document.body.append(backdrop, handle);
function render() {
  root.dataset.sidebar = mobile.matches ? 'expanded' : 'collapsed';
  root.dataset.mobileNav = opened ? 'open' : 'closed';
  const drawer = mobile.matches && opened;
  if (panel) {
    panel.inert = mobile.matches ? !opened : false;
    if (drawer) { panel.setAttribute('role', 'dialog'); panel.setAttribute('aria-modal', 'true'); }
    else { panel.removeAttribute('role'); panel.removeAttribute('aria-modal'); }
  }
  const main = document.querySelector('main');
  if (main) main.inert = drawer;
  document.body.style.overflow = drawer ? 'hidden' : '';
  backdrop.hidden = !drawer;
  handle.hidden = mobile.matches ? opened : true;
  handle.innerHTML = icon(mobile.matches ? 'menu' : 'expand');
  handle.setAttribute('aria-label', 'Open navigation');
  handle.setAttribute('aria-expanded', String(mobile.matches ? opened : mode !== 'hidden'));
  if (collapseButton) {
    const label = mode === 'collapsed' ? 'Expand' : 'Collapse';
    collapseButton.innerHTML = icon(mode === 'collapsed' ? 'expand' : 'collapse') + `<span>${label}</span>`;
    collapseButton.setAttribute('aria-label', `${label} sidebar`); collapseButton.title = `${label} sidebar`;
  }
  if (hideButton) {
    const label = mobile.matches ? 'Close navigation' : 'Hide sidebar';
    hideButton.innerHTML = icon(mobile.matches ? 'close' : 'hide') + `<span>${mobile.matches ? 'Close' : 'Hide'}</span>`;
    hideButton.setAttribute('aria-label', label); hideButton.title = label;
  }
}
function save() { try { localStorage.setItem('peak-sidebar', mode); } catch {} }
function closeDrawer() { opened = false; render(); if (mobile.matches) (previousFocus?.isConnected ? previousFocus : handle).focus(); }
handle.addEventListener('click', () => {
  previousFocus = document.activeElement;
  if (mobile.matches) opened = true; else { mode = 'expanded'; save(); }
  render(); panel?.querySelector('[aria-selected="true"]')?.focus();
});
backdrop.addEventListener('click', closeDrawer);
mobile.addEventListener('change', () => { opened = false; render(); });
document.addEventListener('keydown', event => {
  if (!mobile.matches || !opened) return;
  if (event.key === 'Escape') { event.preventDefault(); closeDrawer(); }
  if (event.key === 'Tab' && panel) {
    const items = [...panel.querySelectorAll('button:not(:disabled)')].filter(button => button.tabIndex >= 0 && button.getClientRects().length);
    const first = items[0], last = items.at(-1);
    if (event.shiftKey && document.activeElement === first) { event.preventDefault(); last?.focus(); }
    else if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first?.focus(); }
  }
});
function prepareSidebar() {
  const tabs = document.querySelector('.tabs');
  if (!tabs || tabs.dataset.sidebarReady) return;
  tabs.dataset.sidebarReady = 'true';
  panel = document.querySelector('.topbar'); panel.id = 'workflow-sidebar';
  const logo = panel.querySelector('.brand img');
  if (logo) logo.src = '/tool-icon.svg';
  panel.setAttribute('aria-label', 'Peak Time Checker navigation');
  tabs.setAttribute('aria-orientation', 'vertical'); tabs.setAttribute('data-orientation', 'vertical');
  for (const tab of tabs.querySelectorAll('[role="tab"]')) {
    const label = tab.textContent.trim(); tab.setAttribute('aria-label', label); tab.title = label; tab.setAttribute('data-orientation', 'vertical');
  }
  const footer = document.createElement('div'); footer.className = 'sidebar-footer';
  footer.innerHTML = '<div class="sidebar-caption">Workspace</div><div class="sidebar-controls"><button type="button" class="sidebar-control" data-action="collapse"></button><button type="button" class="sidebar-control" data-action="hide"></button></div>';
  panel.append(footer);
  collapseButton = footer.querySelector('[data-action=collapse]'); hideButton = footer.querySelector('[data-action=hide]');
  collapseButton.addEventListener('click', () => { mode = mode === 'collapsed' ? 'expanded' : 'collapsed'; save(); render(); });
  hideButton.addEventListener('click', () => { if (mobile.matches) closeDrawer(); else { mode = 'hidden'; save(); render(); handle.focus(); } });
  tabs.addEventListener('click', event => { if (mobile.matches && event.target.closest('[role="tab"]')) closeDrawer(); });
  tabs.addEventListener('keydown', event => {
    if (event.key !== 'ArrowUp' && event.key !== 'ArrowDown') return;
    const buttons = [...tabs.querySelectorAll('[role="tab"]:not(:disabled)')], index = buttons.indexOf(document.activeElement);
    if (index < 0) return;
    event.preventDefault(); event.stopPropagation();
    const next = buttons[(index + (event.key === 'ArrowDown' ? 1 : -1) + buttons.length) % buttons.length]; next.focus(); next.click();
  }, true);
  render();
}
render(); prepareSidebar();
new MutationObserver(prepareSidebar).observe(document.getElementById('root'), { childList: true, subtree: true });
