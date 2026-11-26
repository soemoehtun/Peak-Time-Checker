export function createDataTable(React) {
  const h = React.createElement;
  const filterIcon = h('svg', {width:14,height:14,viewBox:'0 0 24 24',fill:'none',stroke:'currentColor',strokeWidth:1.8,'aria-hidden':true}, h('path',{d:'M3 4h18l-7 8v7l-4 2v-9z'}));
  return function DataTable({endpoint, criteria, kind = 'raw'}) {
    const [sort, setSort] = React.useState({column:null, descending:false});
    const [filters, setFilters] = React.useState([]);
    const [offset, setOffset] = React.useState(0);
    const [onlyQualifying, setOnlyQualifying] = React.useState(false);
    const [data, setData] = React.useState(null);
    const [busy, setBusy] = React.useState(false);
    const [error, setError] = React.useState('');
    const [peakRows, setPeakRows] = React.useState([]);
    const [peakBusy, setPeakBusy] = React.useState(false);
    const [peakError, setPeakError] = React.useState('');
    const peakSet = React.useMemo(() => new Set(peakRows), [peakRows]);
    const peakKey = JSON.stringify({endpoint,criteria,kind});
    const [column, setColumn] = React.useState(null);
    const [draft, setDraft] = React.useState(null);
    const [search, setSearch] = React.useState('');
    const [choices, setChoices] = React.useState({values:[],truncated:false});
    const [choiceError, setChoiceError] = React.useState('');
    const [choicesBusy, setChoicesBusy] = React.useState(false);
    const dialog = React.useRef(null);
    const opener = React.useRef(null);
    const searchInput = React.useRef(null);
    const requestKey = JSON.stringify({endpoint,criteria,filters,sort,offset,onlyQualifying});
    const payload = {criteria,filters,sortColumn:sort.column,descending:sort.descending,offset,limit:50,onlyQualifying};
    async function request(body, signal) {
      const result = await fetch(endpoint, {method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body),signal});
      const json = await result.json();
      if (!result.ok) throw new Error(json.error || 'Could not load the table.');
      return json;
    }
    React.useEffect(() => {
      const controller = new AbortController();
      setBusy(true); setError('');
      const timer = setTimeout(() => request(payload,controller.signal).then(result => {
        if (!controller.signal.aborted) setData(result);
      }).catch(reason => {if (!controller.signal.aborted) setError(reason.message);})
        .finally(() => {if (!controller.signal.aborted) setBusy(false);}),0);
      return () => {clearTimeout(timer);controller.abort();};
    }, [requestKey]);
    React.useEffect(() => {
      if (kind !== 'raw') return;
      const controller = new AbortController();
      setPeakRows([]);setPeakBusy(true);setPeakError('');
      request({mode:'highlights',criteria},controller.signal)
        .then(result=>{if(!controller.signal.aborted)setPeakRows(result.peakRows);})
        .catch(reason=>{if(!controller.signal.aborted)setPeakError(reason.message);})
        .finally(()=>{if(!controller.signal.aborted)setPeakBusy(false);});
      return ()=>controller.abort();
    }, [peakKey]);
    React.useEffect(() => {
      if (column === null) return;
      dialog.current?.showModal();
      searchInput.current?.focus();
    }, [column]);
    const choicesKey = JSON.stringify({column,filters,search,onlyQualifying,criteria});
    React.useEffect(() => {
      if (column === null) return;
      const controller = new AbortController();
      setChoicesBusy(true); setChoiceError('');
      const timer = setTimeout(() => request({...payload,mode:'values',column,search},controller.signal)
        .then(result => {if (!controller.signal.aborted) setChoices(result);})
        .catch(reason => {if (!controller.signal.aborted) setChoiceError(reason.message);})
        .finally(() => {if (!controller.signal.aborted) setChoicesBusy(false);}),200);
      return () => {clearTimeout(timer);controller.abort();};
    }, [choicesKey]);
    const close = () => {dialog.current?.close(); setColumn(null); opener.current?.focus();};
    const showFilter = (index,button) => {
      opener.current = button;
      setDraft(filters.find(filter=>filter.column===index) || {column:index,values:null,excluded:[],operator:'values',value:''});
      setSearch('');setChoices({values:[],truncated:false});setColumn(index);
    };
    const sortBy = (index, descending) => {setSort({column:index,descending});setOffset(0);};
    const apply = () => {
      const active = draft.operator !== 'values' || draft.values !== null || draft.excluded.length;
      setFilters(previous => [...previous.filter(f=>f.column!==column),...(active?[draft]:[])]);
      setOffset(0);close();
    };
    const resetColumn = () => {setFilters(previous=>previous.filter(f=>f.column!==column));setOffset(0);close();};
    const checked = value => draft.values === null ? !draft.excluded.includes(value) : draft.values.includes(value);
    const toggleValue = (value,on) => setDraft(previous => previous.values === null
      ? {...previous,excluded:on?previous.excluded.filter(v=>v!==value):[...previous.excluded,value]}
      : {...previous,values:on?[...previous.values,value]:previous.values.filter(v=>v!==value)});
    const text = value => value === '' || value === null || value === undefined ? '—' : String(value);
    const legend = 'Peak-winning rows';
    const isPeak = (row,index) => kind==='peaks' || peakSet.has(Number(row[0])) || !!data.qualifying[index];
    return h('div',{className:'sheet-card'},
      h('div',{className:'sheet-toolbar'},
        h('div',{className:'sheet-summary','aria-live':'polite'},h('strong',null,kind==='peaks'?'Peak sheet':'Raw sheet'), data&&h('span',null,data.totalExact===false?`${data.rows.length} rows loaded · more available`:`${data.total.toLocaleString()} of ${data.sourceTotal.toLocaleString()} rows`)),
        h('span',{className:'sheet-legend'},h('i',{'aria-hidden':true}),legend),
        kind==='raw'&&h('label',{className:'sheet-only'},h('input',{type:'checkbox',checked:onlyQualifying,onChange:event=>{setOnlyQualifying(event.target.checked);setOffset(0);}}),'Peak rows only'),
        h('button',{type:'button',className:'button button-secondary',disabled:!filters.length&&sort.column===null&&!onlyQualifying,onClick:()=>{setFilters([]);setSort({column:null,descending:false});setOnlyQualifying(false);setOffset(0);}},'Reset view')
      ),
      filters.length>0&&h('div',{className:'sheet-filter-chips'},...filters.map(filter=>h('button',{key:filter.column,type:'button',onClick:()=>{setFilters(previous=>previous.filter(f=>f.column!==filter.column));setOffset(0);},'aria-label':`Remove ${data?.headers[filter.column]} filter`},`${data?.headers[filter.column]} ×`))),
      error&&h('div',{className:'alert',role:'alert'},error),
      peakError&&h('div',{className:'alert',role:'alert'},`Peak highlights unavailable: ${peakError}`),
      h('div',{className:'sheet-load-status',role:'status'},busy?'Updating table…':data?`${filters.length} column filter${filters.length===1?'':'s'} · ${peakBusy?'Finding peak rows…':'Sort and filter across all rows'}`:'Loading table…'),
      data&&h('div',{className:'table-scroll sheet-scroll','aria-busy':busy,tabIndex:0,'aria-label':`${kind==='peaks'?'Peak':'Raw'} data table`},h('table',null,
        h('thead',null,h('tr',null,...data.headers.map((name,index)=>h('th',{key:index,scope:'col','aria-sort':sort.column===index?(sort.descending?'descending':'ascending'):'none'},
          h('div',{className:'sheet-column-heading'},
            h('button',{type:'button',className:'sheet-sort',title:`Sort ${name} ${sort.column===index&&!sort.descending?'descending':'ascending'}`,onClick:()=>sortBy(index,sort.column===index&&!sort.descending)},name,sort.column===index&&h('span',{'aria-hidden':true},sort.descending?'↓':'↑')),
            h('button',{type:'button',className:'sheet-filter-button','data-active':filters.some(f=>f.column===index),'aria-label':`Filter ${name}`,'aria-haspopup':'dialog',onClick:event=>showFilter(index,event.currentTarget)},filterIcon)
          )
        )))),
        h('tbody',null,...data.rows.map((row,index)=>h('tr',{key:index,'data-qualifying':isPeak(row,index)},...data.headers.map((name,col)=>h('td',{key:col,title:text(row[col])},col===0&&isPeak(row,index)&&h('span',{className:'sheet-row-marker',title:legend,'aria-label':legend}),text(row[col]))))),
          !data.rows.length&&h('tr',null,h('td',{colSpan:data.headers.length,className:'sheet-no-rows'},'No rows match these filters. Clear a filter or reset the view.')))
      )),
      data&&h('div',{className:'pagination sheet-pagination'},h('span',null,data.total?`Rows ${offset+1}–${Math.min(offset+data.rows.length,data.total)}${data.totalExact===false?' · more available':` of ${data.total}`}`:'0 rows'),h('div',null,
        h('button',{type:'button',className:'button button-secondary',disabled:offset===0||busy,onClick:()=>setOffset(Math.max(0,offset-50))},'Previous'),
        h('button',{type:'button',className:'button button-secondary',disabled:!data.hasMore||busy,onClick:()=>setOffset(offset+50)},'Next'))),
      column!==null&&draft&&h('dialog',{ref:dialog,className:'sheet-filter-dialog','aria-labelledby':'sheet-filter-title',onCancel:event=>{event.preventDefault();close();}},
        h('div',{className:'sheet-filter-header'},h('h2',{id:'sheet-filter-title'},`Filter ${data?.headers[column]}`),h('button',{type:'button',className:'icon-button','aria-label':'Close filter',onClick:close},'×')),
        h('div',{className:'sheet-filter-body'},
          h('div',{className:'sheet-sort-actions'},h('button',{type:'button',className:'button button-secondary',onClick:()=>{sortBy(column,false);close();}},'↑ Sort ascending'),h('button',{type:'button',className:'button button-secondary',onClick:()=>{sortBy(column,true);close();}},'↓ Sort descending')),
          h('label',{className:'sheet-condition-label'},'Filter condition',h('select',{value:draft.operator,onChange:event=>setDraft({...draft,operator:event.target.value,values:null,excluded:[]})},...[
            ['values','Choose values'],['contains','Text contains'],['equals','Equals'],['gt','Greater than'],['gte','Greater than or equal'],['lt','Less than'],['lte','Less than or equal']
          ].map(([value,label])=>h('option',{key:value,value},label)))),
          draft.operator!=='values'?h('input',{className:'text-input',value:draft.value,'aria-label':'Filter value',placeholder:'Enter a value',onChange:event=>setDraft({...draft,value:event.target.value})}):h(React.Fragment,null,
            h('div',{className:'sheet-value-search'},h('input',{ref:searchInput,type:'text',value:search,placeholder:'Search values…','aria-label':'Search filter values',onChange:event=>setSearch(event.target.value),onKeyDown:event=>{if(event.key==='Escape'&&search){event.preventDefault();event.stopPropagation();setSearch('');}}}),search&&h('button',{type:'button','aria-label':'Clear value search',onClick:()=>{setSearch('');searchInput.current?.focus();}},'×')),
            h('label',{className:'sheet-select-all'},h('input',{type:'checkbox',checked:draft.values===null&&!draft.excluded.length,onChange:event=>setDraft({...draft,values:event.target.checked?null:[],excluded:[]})}),'Select All'),
            h('div',{className:'sheet-filter-values','aria-busy':choicesBusy},choicesBusy?h('p',{className:'field-detail'},'Loading values…'):choiceError?h('p',{className:'alert',role:'alert'},choiceError):h(React.Fragment,null,...choices.values.map(value=>h('label',{key:value},h('input',{type:'checkbox',checked:checked(value),onChange:event=>toggleValue(value,event.target.checked)}),h('span',null,value===''?'(Blanks)':value))),!choices.values.length&&h('p',{className:'field-detail'},'No matching values.'))),
            choices.truncated&&h('p',{className:'field-detail'},'Showing up to 1,000 values. Search to find more; Select All includes every value.')
          )
        ),
        h('div',{className:'sheet-filter-footer'},h('button',{type:'button',className:'text-button',onClick:resetColumn},'Clear column filter'),h('button',{type:'button',className:'button button-secondary',onClick:close},'Cancel'),h('button',{type:'button',className:'button button-primary',disabled:!!choiceError&&draft.operator==='values',onClick:apply},'Apply filter'))
      )
    );
  };
}
