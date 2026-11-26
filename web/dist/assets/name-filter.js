export function createNameFilter(React, jsx, Picker, request) {
  return function NameFilter({ upload, sheet, entity, selected = null, onChange, disabled }) {
    const [names, setNames] = React.useState([]);
    const [loading, setLoading] = React.useState(false);
    const [error, setError] = React.useState('');
    const [draft, setDraft] = React.useState(null);
    React.useEffect(() => {
      setNames([]);
      setError('');
      if (!upload || entity < 0) return;
      const controller = new AbortController();
      setLoading(true);
      const query = new URLSearchParams({ sheet, column: String(entity) });
      request(`/api/uploads/${upload.id}/names?${query}`, { signal: controller.signal })
        .then(result => { if (!controller.signal.aborted) setNames(result.names); })
        .catch(reason => { if (!controller.signal.aborted) setError(reason.message); })
        .finally(() => { if (!controller.signal.aborted) setLoading(false); });
      return () => controller.abort();
    }, [upload?.id, sheet, entity]);
    return jsx.jsx(Picker, {
      title: 'Names / groups', dialogTitle: 'Select names / groups', variant: 'export',
      summary: selected === null ? 'All' : `${selected.length} selected`,
      detail: error || (loading ? 'Loading names…' : undefined),
      help: 'Process all names, or select specific values from the Name column.',
      searchLabel: 'Search names / groups…',
      disabled: disabled || !upload || entity < 0 || loading || !!error,
      onOpen: () => setDraft(selected === null ? null : [...selected]),
      onApply: () => onChange(draft), applyLabel: 'Apply',
      applyDisabled: draft !== null && draft.length === 0,
      footer: draft === null ? 'All names' : `${draft.length} selected`,
      toolbar: jsx.jsx('button', { className: 'text-button', type: 'button', onClick: () => setDraft(null), children: 'Select All' }),
      children: search => {
        const matches = names.filter(name => name.toLowerCase().includes(search));
        matches.sort((a, b) => Number(draft?.includes(b)) - Number(draft?.includes(a)));
        return jsx.jsxs('div', { className: 'column-picker-options', children: [
          jsx.jsxs('label', { children: [
            jsx.jsx('input', { type: 'checkbox', checked: draft === null, onChange: event => setDraft(event.target.checked ? null : []) }),
            jsx.jsx('span', { children: 'All names / groups' })
          ] }),
          ...matches.slice(0, 200).map(name => jsx.jsxs('label', { 'data-selected': !!draft?.includes(name), children: [
            jsx.jsx('input', { type: 'checkbox', checked: !!draft?.includes(name), onChange: event => {
              const checked = event.target.checked;
              setDraft(previous => checked ? [...(previous || []), name] : (previous || []).filter(value => value !== name));
            } }),
            jsx.jsx('span', { children: name })
          ] }, name)),
          !matches.length && jsx.jsx('p', { className: 'field-detail', children: 'No matching names.' }),
          matches.length > 200 && jsx.jsx('p', { className: 'field-detail', children: `Showing 200 of ${matches.length} names. Search to narrow the list.` })
        ] });
      }
    });
  };
}
