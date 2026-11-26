// Keep vertical keyboard navigation and accessible labels on the compact rail.
function prepareSidebar() {
  const tabs = document.querySelector('.tabs');
  if (!tabs || tabs.dataset.sidebarReady) return;
  tabs.dataset.sidebarReady = 'true';
  tabs.setAttribute('aria-orientation', 'vertical');
  tabs.setAttribute('data-orientation', 'vertical');
  for (const tab of tabs.querySelectorAll('[role="tab"]')) {
    const label = tab.textContent.trim();
    tab.setAttribute('aria-label', label);
    tab.title = label;
    tab.setAttribute('data-orientation', 'vertical');
  }
  tabs.addEventListener('keydown', event => {
    if (event.key !== 'ArrowUp' && event.key !== 'ArrowDown') return;
    const buttons = [...tabs.querySelectorAll('[role="tab"]:not(:disabled)')];
    const index = buttons.indexOf(document.activeElement);
    if (index < 0) return;
    event.preventDefault();
    event.stopPropagation();
    const next = buttons[(index + (event.key === 'ArrowDown' ? 1 : -1) + buttons.length) % buttons.length];
    next.focus();
    next.click();
  }, true);
}
prepareSidebar();
new MutationObserver(prepareSidebar).observe(document.getElementById('root'), { childList: true, subtree: true });
