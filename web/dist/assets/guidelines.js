export function createGuidelines(React) {
  const h = React.createElement;
  const sections = {
    en: [
      ['Choose your file', 'Upload an XLSX or CSV file and select its worksheet. Map the Name, Date, and optional Time columns. Use Names / groups to process specific values; All includes every name.'],
      ['Date display', 'Without a separate Time column: DD-MMM (default), DD-MMM-YYYY, YYYY-MM-DD, or MM/DD/YYYY. With a Time column: D-MMM HH:MM (default) or D-MMM-YYYY HH:MM. These choices format the results, not the source file.'],
      ['Define the peak', 'For one KPI, the highest valid value wins. For multiple KPIs, enter a threshold for each and choose one Priority KPI. A row must meet every threshold; the highest Priority KPI value wins. Percentage thresholds such as 70% are supported.'],
      ['Invalid and missing KPI values', 'NULL, NIL, #DIV/0!, DIV/0, /0, blank cells, and other nonnumeric KPI values are treated as invalid for peak calculation. NaN and infinite values are also invalid. They are skipped, not replaced with zero. With multiple selected KPIs, a row is skipped if any selected KPI is invalid. If a name/date group has no valid qualifying rows, no peak result is produced for that group. Numeric 0 is valid and can qualify under your threshold rules. Invalid KPI values are counted in the validation summary. Raw Data keeps the original error text or blanks; invalid values in other, nonselected columns can also remain in exported winning rows. The app does not repair formulas or automatically clean these values.'],
      ['Choose the grouping', 'Per day finds a peak for each name and date. All time finds one peak for each name across the selected worksheet. Equal peaks use the earlier valid timestamp; if times cannot distinguish them, the first source row is kept.'],
      ['Review Raw data', 'Only the selected Names / groups are shown. Rows appear first; green highlights are added after peak calculation finishes. Green means an actual peak-winning row, not simply a row that meets the thresholds. Peak rows only hides non-winning rows.'],
      ['Sort and filter', 'Click a column heading to switch ascending/descending order. The filter icon opens value checkboxes and text/number conditions. Filters apply across the dataset. Reset view clears table filters and sorting, while keeping your Setup selections. Table filters do not recalculate the peak winners or change the export.'],
      ['Process and Cancel', 'Select Process to calculate results. Cancel stops a starting/running analysis or clears the current results. Your uploaded file and mappings remain available, so you can run the analysis again.'],
      ['Export results', 'View results, then choose Export XLSX to download the workbook. The workbook contains Peak Results with the selected source columns from each winning row, plus Raw Data with all rows and columns from the selected worksheet. Raw Data is unaffected by name selections or export column choices. For XLSX input, Raw Data retains the source worksheet cell values, data types, formatting, column widths, and row heights. For CSV input, all Raw Data fields remain text without numeric conversion. Analysis metadata (Entity, Group Date, Priority KPI, Peak Value, Peak Date, Peak Timestamp, Tie Count, Source Sheet, and Source Row) is omitted from XLSX. Mapped Name, Date, and Time columns are included automatically and are hidden from the Columns to export picker. Use that picker for the remaining columns. Numeric source values are written as Excel numbers; names retain their text and date/time fields retain their format.']
    ],
    my: [
      ['ဖိုင်နှင့် ကော်လံများ ရွေးချယ်ခြင်း', 'XLSX သို့မဟုတ် CSV ဖိုင်ကို တင်ပြီး worksheet ရွေးပါ။ Name၊ Date နှင့် လိုအပ်ပါက Time ကော်လံကို သတ်မှတ်ပါ။ Names / groups တွင် လုပ်ဆောင်လိုသည့် နာမည်များကို ရွေးနိုင်ပြီး All ဆိုလျှင် နာမည်အားလုံး ပါဝင်ပါမည်။'],
      ['ရက်စွဲဖော်ပြပုံ', 'Time ကော်လံ သီးခြားမရွေးထားလျှင် DD-MMM (မူလသတ်မှတ်ချက်)၊ DD-MMM-YYYY၊ YYYY-MM-DD၊ MM/DD/YYYY ကို ရွေးနိုင်ပါသည်။ Time ကော်လံ ရွေးထားလျှင် D-MMM HH:MM (မူလသတ်မှတ်ချက်) သို့မဟုတ် D-MMM-YYYY HH:MM ကို ရွေးနိုင်ပါသည်။ ဤရွေးချယ်မှုသည် ရလဒ်၏ ဖော်ပြပုံကိုသာ ပြောင်းပါသည်။'],
      ['Peak စည်းမျဉ်း သတ်မှတ်ခြင်း', 'KPI တစ်ခုသာ ရွေးထားလျှင် မှန်ကန်သည့် တန်ဖိုးများအနက် အမြင့်ဆုံးတန်ဖိုးကို ရွေးပါသည်။ KPI အများအပြား ရွေးထားလျှင် တစ်ခုချင်းစီအတွက် threshold ထည့်ပြီး Priority KPI တစ်ခု ရွေးပါ။ Threshold အားလုံးနှင့် ကိုက်ညီသည့် row များအနက် Priority KPI အမြင့်ဆုံး row ကို ရွေးပါသည်။ 70% ကဲ့သို့သော ရာခိုင်နှုန်းကိုလည်း ထည့်နိုင်ပါသည်။'],
      ['မှားယွင်းသော သို့မဟုတ် ပျောက်နေသော KPI တန်ဖိုးများ', 'NULL၊ NIL၊ #DIV/0!၊ DIV/0၊ /0၊ ဗလာ cell နှင့် ကိန်းဂဏန်းမဟုတ်သော KPI တန်ဖိုးများကို Peak တွက်ချက်ရာတွင် မမှန်ကန်သော တန်ဖိုးအဖြစ် သတ်မှတ်ပါသည်။ NaN နှင့် အဆုံးမရှိသော တန်ဖိုးများလည်း မပါဝင်ပါ။ ထိုတန်ဖိုးများကို 0 အဖြစ် မပြောင်းဘဲ ကျော်သွားပါသည်။ KPI အများအပြား ရွေးထားလျှင် ရွေးထားသော KPI တစ်ခုခု မမှန်ကန်သည့် row တစ်ခုလုံးကို Peak ရွေးချယ်မှုမှ ဖယ်ပါသည်။ နာမည်/ရက်စွဲ အုပ်စုတစ်ခုတွင် စည်းမျဉ်းပြည့်သော မှန်ကန်သည့် row မရှိလျှင် ထိုအုပ်စုအတွက် Peak ရလဒ် မထုတ်ပေးပါ။ ကိန်းဂဏန်း 0 သည် မှန်ကန်သော တန်ဖိုးဖြစ်ပြီး threshold စည်းမျဉ်းအတိုင်း ပါဝင်နိုင်ပါသည်။ မမှန်ကန်သော KPI တန်ဖိုးအရေအတွက်ကို validation အကျဉ်းချုပ်တွင် ဖော်ပြပါသည်။ Raw Data တွင် မူရင်း error စာသားနှင့် ဗလာ cell များကို ဆက်ထားပါသည်။ မရွေးထားသော ကော်လံများရှိ error များသည် Peak row export တွင်လည်း ပါနိုင်ပါသည်။ App သည် formula များကို ပြုပြင်ခြင်း သို့မဟုတ် ထိုတန်ဖိုးများကို အလိုအလျောက် ရှင်းလင်းခြင်း မပြုပါ။'],
      ['အုပ်စုခွဲပုံ ရွေးချယ်ခြင်း', 'Per day သည် နာမည်တစ်ခု၏ တစ်ရက်ချင်းစီအတွက် Peak ရှာပါသည်။ All time သည် ရွေးထားသော worksheet တစ်ခုလုံးမှ နာမည်တစ်ခုလျှင် Peak တစ်ခု ရှာပါသည်။ တန်ဖိုးတူလျှင် စောသော ရက်စွဲ/အချိန်ကို ဦးစားပေးပြီး အချိန်ဖြင့် မခွဲနိုင်လျှင် မူရင်းဖိုင်၏ ပထမ row ကို ယူပါသည်။'],
      ['Raw data ကြည့်ရှုခြင်း', 'Names / groups တွင် ရွေးထားသည့် နာမည်များကိုသာ ပြပါသည်။ Data ကို အရင်ပြပြီး Peak တွက်ချက်ပြီးမှ အစိမ်းရောင် highlight ပြပါသည်။ အစိမ်းရောင်သည် စည်းမျဉ်းပြည့်ရုံသာမဟုတ်ဘဲ တကယ် Peak ဖြစ်သည့် row ကို ဆိုလိုပါသည်။ Peak rows only ဖြင့် Peak row များကိုသာ ကြည့်နိုင်ပါသည်။'],
      ['အစီအစဉ်ပြောင်းခြင်းနှင့် စစ်ထုတ်ခြင်း', 'ကော်လံခေါင်းစဉ်ကို နှိပ်၍ အငယ်မှအကြီး၊ အကြီးမှအငယ် စီနိုင်ပါသည်။ Filter ပုံလေးမှ တန်ဖိုးများကို checkbox ဖြင့် ရွေးနိုင်ပြီး စာသား/ကိန်းဂဏန်း စည်းကမ်းများလည်း သတ်မှတ်နိုင်ပါသည်။ Filter သည် data တစ်ခုလုံးအပေါ် သက်ရောက်ပါသည်။ Reset view သည် ဇယား၏ filter နှင့် စီထားပုံကိုသာ ရှင်းပြီး Setup ရွေးချယ်မှုများကို ဆက်ထိန်းထားပါသည်။ ဇယား filter သည် Peak ရွေးချယ်မှုနှင့် export ကို မပြောင်းပါ။'],
      ['Process နှင့် Cancel', 'ရလဒ်တွက်ချက်ရန် Process ကို နှိပ်ပါ။ Cancel သည် စတင်နေသော/လုပ်ဆောင်နေသော analysis ကို ရပ်ပြီး လက်ရှိရလဒ်ကို ရှင်းနိုင်ပါသည်။ တင်ထားသောဖိုင်နှင့် mapping များ မပျောက်သဖြင့် ပြန်လည်တွက်ချက်နိုင်ပါသည်။'],
      ['ရလဒ် ထုတ်ယူခြင်း', 'View results မှ ရလဒ်ကိုကြည့်ပြီး Export XLSX ကို နှိပ်၍ ထုတ်ယူပါ။ Workbook တွင် Peak Results sheet ၌ Peak ဖြစ်သည့် row ၏ ရွေးထားသော မူရင်းကော်လံများ ပါဝင်ပြီး Raw Data sheet ၌ ရွေးထားသော worksheet ၏ row နှင့် ကော်လံအားလုံး ပါဝင်ပါသည်။ Names / groups နှင့် export ကော်လံရွေးချယ်မှုများသည် Raw Data ကို မပြောင်းလဲပါ။ XLSX input အတွက် Raw Data တွင် မူရင်း cell တန်ဖိုး၊ data type၊ format၊ ကော်လံအကျယ်နှင့် row အမြင့်တို့ကို ထိန်းထားပါသည်။ CSV input အတွက် Raw Data field များကို number အဖြစ် မပြောင်းဘဲ စာသားအတိုင်း ထားပါသည်။ XLSX တွင် Entity မှ Source Row အထိ analysis အချက်အလက်ကော်လံများ မပါဝင်ပါ။ သတ်မှတ်ထားသော Name၊ Date၊ Time ကော်လံများသည် output တွင် အလိုအလျောက်ပါဝင်ပြီး Columns to export စာရင်းတွင် မပြပါ။ ထိုစာရင်းမှ ကျန်ကော်လံများကို ရွေးပါ။ ကိန်းဂဏန်းများကို Excel number အဖြစ် သိမ်းပြီး နာမည်နှင့် ရက်စွဲ/အချိန်များကို သင့်လျော်သော ပုံစံဖြင့် ထိန်းထားပါသည်။']
    ]
  };
  function BookIcon({size=18}) {
    return h('svg',{width:size,height:size,viewBox:'0 0 24 24',fill:'none',stroke:'currentColor',strokeWidth:1.7,strokeLinecap:'round',strokeLinejoin:'round','aria-hidden':true},h('path',{d:'M12 7v14M3 3h5a4 4 0 0 1 4 4 4 4 0 0 1 4-4h5v16h-5a4 4 0 0 0-4 2 4 4 0 0 0-4-2H3z'}));
  }
  function Guidelines() {
    const [language,setLanguage]=React.useState(()=>{try{return localStorage.getItem('peak-guide-language')==='my'?'my':'en';}catch{return 'en';}});
    const choose = value => {setLanguage(value);try{localStorage.setItem('peak-guide-language',value);}catch{}};
    return h('div',{className:'guide-page',lang:language},
      h('div',{className:'guide-intro'},h('div',null,h('h2',null,language==='en'?'A guide to finding your peak rows':'Peak row ရှာဖွေရန် လမ်းညွှန်'),h('p',null,language==='en'?'From source data to a clean XLSX result.':'မူရင်း data မှ XLSX ရလဒ်အထိ အသုံးပြုပုံ။')),
        h('div',{className:'guide-language',role:'group','aria-label':'Guide language'},h('button',{type:'button','aria-pressed':language==='en',onClick:()=>choose('en')},'English'),h('button',{type:'button','aria-pressed':language==='my',onClick:()=>choose('my')},'မြန်မာ'))),
      h('div',{className:'guide-sections'},...sections[language].map(([title,body],index)=>h('section',{className:'guide-card',key:index},h('span',{className:'guide-step','aria-hidden':true},String(index+1).padStart(2,'0')),h('div',null,h('h3',null,title),h('p',null,body)))))
    );
  }
  function GuidePopup() {
    const dialog = React.useRef(null);
    const id = React.useId();
    const [open, setOpen] = React.useState(false);
    React.useEffect(() => {
      if (!open) return;
      const previous = document.body.style.overflow;
      document.body.style.overflow = 'hidden';
      return () => { document.body.style.overflow = previous; };
    }, [open]);
    const close = () => dialog.current?.close();
    return h(React.Fragment, null,
      h('button', {type:'button', className:'guide-trigger', 'aria-label':'Open user guide', 'aria-haspopup':'dialog', 'aria-controls':id,
        onClick:() => {dialog.current.showModal(); setOpen(true);}}, h(BookIcon, {size:18}), h('span', null, 'Guide')),
      h('dialog', {ref:dialog, id, className:'guide-dialog', 'aria-labelledby':id+'-title', onClose:()=>setOpen(false),
        onClick:event => {if(event.target===dialog.current) {const rect=dialog.current.getBoundingClientRect(); if(event.clientX<rect.left || event.clientX>rect.right || event.clientY<rect.top || event.clientY>rect.bottom) close();}}},
        h('div', {className:'guide-dialog-header'}, h('h2', {id:id+'-title'}, 'User guide'),
          h('button', {type:'button', className:'guide-close', 'aria-label':'Close guide', onClick:close}, '×')),
        h('div', {className:'guide-dialog-body'}, h(Guidelines))));
  }
  return {Guidelines,BookIcon,GuidePopup};
}
