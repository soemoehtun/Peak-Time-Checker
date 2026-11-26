(() => {
  const root=document.documentElement;
  const system=matchMedia('(prefers-color-scheme: dark)');
  let saved;
  try { saved=localStorage.getItem('peak-theme'); } catch {}
  if(saved!=='light'&&saved!=='dark')saved=null;
  const paths={sun:'<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M2 12h2M20 12h2M5 5l1.5 1.5M17.5 17.5L19 19M5 19l1.5-1.5M17.5 6.5L19 5"/>',moon:'<path d="M20.8 13a8.8 8.8 0 0 1-9.8-9.8A9 9 0 1 0 20.8 13z"/>'};
  function controls() {
    const dark=root.dataset.theme==='dark';
    for(const button of document.querySelectorAll('[data-theme-toggle]')){
      const label=`Switch to ${dark?'light':'dark'} mode`;
      button.setAttribute('aria-label',label);button.title=label;
      button.setAttribute('aria-pressed',String(dark));
      button.innerHTML=`<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${dark?paths.sun:paths.moon}</svg><span>${dark?'Light mode':'Dark mode'}</span>`;
    }
  }
  function apply(theme){root.dataset.theme=theme;root.style.colorScheme=theme;document.querySelector('meta[name=theme-color]')?.setAttribute('content',theme==='dark'?'#171a18':'#fafbfa');controls();}
  apply(saved||(system.matches?'dark':'light'));
  document.addEventListener('peak-theme-controls-ready',controls);
  document.addEventListener('click',event=>{
    if(!event.target.closest('[data-theme-toggle]'))return;
    saved=root.dataset.theme==='dark'?'light':'dark';
    try{localStorage.setItem('peak-theme',saved);}catch{}
    apply(saved);
  });
  system.addEventListener('change',()=>{if(!saved)apply(system.matches?'dark':'light');});
})();
