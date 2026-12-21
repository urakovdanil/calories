const form=document.getElementById('entry'), statusEl=document.getElementById('status'), save=document.getElementById('save');
const keys=['date','weight','calories','protein','fat','carbs','steps','training'];
const nutritionKeys=['calories','protein','fat','carbs'];
const missingStatus='missing', trackedStatus='tracked';
const statusLabels={tracked:'Учтено',missing:'Нет данных, вероятен перебор'};
const columnLabels={weight:'Вес, кг',calories:'ккал',protein:'Белки, г',fat:'Жиры, г',carbs:'Углеводы, г',steps:'Шаги',training:'Тренировка'};
const normKeys=['protein','fat','carbs'], normLetters={protein:'Б',fat:'Ж',carbs:'У'};
const dayNames=['Понедельник','Вторник','Среда','Четверг','Пятница','Суббота','Воскресенье'], dayShort=['Пн','Вт','Ср','Чт','Пт','Сб','Вс'];
let records=[], version=null, generation=0;
/* The saved day before the form's date, whose nutrition the form also edits; null when there is none. */
let prevRow=null;
/* Trainer programs: own version and generation guard, like the entries'. */
let programsVersion=null, programsGeneration=0, programsBusy=false, programDirty=false;

const localISO=d=>`${d.getFullYear()}-${String(d.getMonth()+1).padStart(2,'0')}-${String(d.getDate()).padStart(2,'0')}`;
const dotted=iso=>iso.split('-').reverse().join('.');
const longDate=iso=>new Intl.DateTimeFormat('ru-RU',{weekday:'long',day:'numeric',month:'long',timeZone:'UTC'}).format(new Date(iso+'T12:00:00Z'));
const precise=value=>Number(value).toLocaleString('ru-RU',{maximumFractionDigits:3});
const number=(value,digits=0)=>Number(value).toLocaleString('ru-RU',{minimumFractionDigits:digits,maximumFractionDigits:digits});
const signedGrams=diff=>diff===0?'±0':(diff>0?'+':'\u2212')+precise(Math.abs(diff));
const plural=(n,one,few,many)=>n%10===1&&n%100!==11?one:n%10>=2&&n%10<=4&&(n%100<10||n%100>=20)?few:many;
const errorText=error=>error instanceof TypeError?'Нет связи с сервером. Проверьте подключение.':error.message;

/* The signed difference from the norm, coloured beyond 10%, with a text label for screen readers. */
function normDiff(actual,target){
  const result=Norms.judge(actual,target);
  if(!result)return '';
  const span=document.createElement('span'), label=document.createElement('span');
  span.className='norm-diff'+(result.state==='ok'?'':' '+result.state);span.title=`Норма ${precise(target)}\u00a0г`;
  span.textContent=signedGrams(result.diff);
  label.className='visually-hidden';
  label.textContent=` г к норме ${precise(target)} г${result.state==='under'?', недобор':result.state==='over'?', перебор':''}`;
  span.append(label);return span;
}
/* Day form: the norm under each of Б/Ж/У, and what is left or over. Hidden without a norm or nutrition.
   Both nutrition sections: the day's ('') and the previous day's ('prev_'). */
function updateNormHints(){normHints('',form.elements.date.value);normHints('prev_',prevRow?.date);}
function normHints(prefix,date){
  const norm=!date||form.elements[prefix+'nutrition_missing'].checked?null:Norms.forDate(date);
  for(const key of normKeys){
    const hint=document.getElementById(prefix+key+'-norm');
    hint.hidden=!norm;
    if(!norm){hint.textContent='';continue;}
    const result=Norms.judge(form.elements[prefix+key].value,norm[key]);
    let text=`норма ${precise(norm[key])}\u00a0г`;
    if(result)text+=result.diff<0?` · осталось ${precise(-result.diff)}\u00a0г`:result.diff>0?` · перебор ${precise(result.diff)}\u00a0г`:' · ровно норма';
    hint.textContent=text;
  }
}

/* The previous day's section is off (fields disabled, so never validated or sent) while hidden. */
function nutritionMode(prefix=''){
  const missing=form.elements[prefix+'nutrition_missing'].checked, off=prefix!==''&&!prevRow;
  for(const key of nutritionKeys){const input=form.elements[prefix+key];input.disabled=missing||off;input.required=!missing;}
  if(prefix!=='')form.elements.prev_steps.disabled=off;
  if(prefix==='')document.getElementById('nutrition-note').hidden=!missing;
  updateNormHints();
}
form.elements.nutrition_missing.addEventListener('change',()=>nutritionMode());
form.elements.prev_nutrition_missing.addEventListener('change',()=>nutritionMode('prev_'));
form.elements.date.value=localISO(new Date());
function status(text,error=false){statusEl.textContent=text;statusEl.classList.toggle('error',error);statusEl.setAttribute('role',error?'alert':'status');}
function updateWeekday(){const value=form.elements.date.value;const date=new Date(value+'T12:00:00Z');const weekday=value&&Number.isFinite(date.getTime())?new Intl.DateTimeFormat('ru-RU',{weekday:'long',timeZone:'UTC'}).format(date):'';document.getElementById('date-weekday').textContent=weekday?weekday[0].toUpperCase()+weekday.slice(1):'';}
updateWeekday();
function mode(){
  updateWeekday();updateNormHints();
  const current=form.elements.date.value, exists=records.some(r=>r.date===current);
  document.getElementById('mode').textContent=exists?'Редактирование сохранённого дня':'Новая запись';
  save.textContent=exists?'Сохранить изменения':'Сохранить день';
  for(const tr of document.getElementById('history').rows){const editing=tr.dataset.date===current;tr.classList.toggle('is-editing',editing);if(editing)tr.setAttribute('aria-current','true');else tr.removeAttribute('aria-current');}
}
function loadDay(date){const row=records.find(r=>r.date===date);for(const key of keys.slice(1))form.elements[key].value=row?row[key]:'';form.elements.nutrition_missing.checked=row?.nutrition_status===missingStatus;nutritionMode();loadPrev();mode();status(row?'Запись загружена. Измените поля и сохраните.':'Заполните показатели за выбранную дату.');}
/* The previous day's nutrition and steps, so a morning save can hold today's weight and yesterday's
   БЖУ and steps without switching dates. Shown only when that day is saved; open while its nutrition is unknown. */
function loadPrev(){
  const n=Norms.dayNumber(form.elements.date.value), date=n===null?null:Norms.isoOf(n-1);
  prevRow=records.find(r=>r.date===date)||null;
  const details=document.getElementById('prev-day');
  details.hidden=!prevRow;
  if(prevRow){
    for(const key of [...nutritionKeys,'steps'])form.elements['prev_'+key].value=prevRow[key];
    form.elements.prev_nutrition_missing.checked=prevRow.nutrition_status===missingStatus;
    details.open=prevRow.nutrition_status===missingStatus;
    const yesterday=Norms.isoOf(Norms.dayNumber(localISO(new Date()))-1);
    document.getElementById('prev-summary').textContent=`Питание и шаги за ${date===yesterday?'вчера, ':''}${longDate(date)}`;
  }
  nutritionMode('prev_');
}
function openDay(date){
  if(tabs[0].getAttribute('aria-selected')!=='true')selectTab(tabs[0]);
  form.elements.date.value=date;loadDay(date);
  document.getElementById('form-title').scrollIntoView({behavior:'auto',block:'start'});
  form.elements.weight.focus({preventScroll:true});
}

/* Today strip: today's entry, or the latest one with a prompt to fill today. */
function renderToday(){
  const today=localISO(new Date()), title=document.getElementById('today-title'), state=document.getElementById('today-state');
  const stats=document.getElementById('today-stats'), fill=document.getElementById('today-fill');
  stats.replaceChildren();
  const row=records.find(r=>r.date===today)||records.reduce((latest,r)=>!latest||r.date>latest.date?r:latest,null);
  const isToday=row?.date===today;
  title.textContent=isToday||!row?`Сегодня, ${longDate(today)}`:`Последняя запись: ${longDate(row.date)}`;
  state.textContent=isToday?'День записан.':row?'За сегодня записи ещё нет.':'Записей пока нет. Заполните первый день в форме ниже.';
  fill.hidden=isToday||!row;
  if(!row)return;
  const weight=WeightChart.prepare(records).find(p=>p.date===row.date);
  const steps=ActivityCharts.prepare(records).find(p=>p.date===row.date);
  const week=avg=>`среднее за 7\u00a0дней: ${avg}`;
  function stat(label,value,unit,sub,kind){
    const group=document.createElement('div'), dt=document.createElement('dt'), dd=document.createElement('dd'), big=document.createElement('span');
    dt.textContent=label;big.className='today-value'+(kind?' '+kind:'');big.textContent=value;
    if(unit){const small=document.createElement('small');small.textContent=unit;big.append(small);}
    dd.append(big);
    if(sub){const line=document.createElement('span');line.className='today-sub';line.textContent=sub;dd.append(line);}
    group.append(dt,dd);stats.append(group);
  }
  stat('Вес',precise(row.weight),'кг',week(weight?.average==null?'—':number(weight.average,1)+'\u00a0кг'));
  if(row.nutrition_status===missingStatus)stat('Калории','Нет данных','', 'ресторан или доставка','missing');
  else stat('Калории',number(row.calories),'ккал',`Б\u00a0${number(row.protein)}\u00a0г, Ж\u00a0${number(row.fat)}\u00a0г, У\u00a0${number(row.carbs)}\u00a0г`);
  const norm=row.nutrition_status===missingStatus?null:Norms.forDate(row.date);
  if(norm){
    const group=document.createElement('div'), dt=document.createElement('dt'), dd=document.createElement('dd'), lines=document.createElement('span');
    dt.textContent='БЖУ к норме';lines.className='norm-lines';
    for(const key of normKeys){
      const line=document.createElement('span'), letter=document.createElement('b');
      line.className='norm-line';letter.textContent=normLetters[key];
      line.append(letter,`${precise(row[key])} / ${precise(norm[key])}\u00a0г`,normDiff(row[key],norm[key]));
      lines.append(line);
    }
    const sub=document.createElement('span');sub.className='today-sub';sub.textContent=`норма с ${dotted(norm.startDate)}`;
    dd.append(lines,sub);group.append(dt,dd);stats.append(group);
  }
  stat('Шаги',row.steps===''?'—':number(row.steps),'',week(steps?.average==null?'—':number(steps.average)));
  stat('Тренировка',row.training||'—','','','text');
}
document.getElementById('today-fill').onclick=()=>openDay(localISO(new Date()));

function render(){
  const tbody=document.getElementById('history');tbody.replaceChildren();
  const q=document.getElementById('search').value.trim().toLowerCase();
  let visible=0;
  for(const row of records){
    const date=dotted(row.date);
    if(q&&!`${date} ${row.date} ${row.training} ${statusLabels[row.nutrition_status]}`.toLowerCase().includes(q))continue;
    visible++;
    const tr=document.createElement('tr');tr.dataset.date=row.date;
    const cell=(text,className,label)=>{const td=document.createElement('td');td.textContent=text;if(className)td.className=className;if(label)td.dataset.label=label;tr.append(td);return td;};
    cell(date,'date');
    cell(precise(row.weight),'',columnLabels.weight);
    if(row.nutrition_status===missingStatus)cell(statusLabels.missing,'nutrition-missing').colSpan=nutritionKeys.length;
    else{
      const norm=Norms.forDate(row.date);
      for(const key of nutritionKeys){const td=cell(row[key]===''?'—':precise(row[key]),'',columnLabels[key]);if(norm&&key in normLetters)td.append(normDiff(row[key],norm[key]));}
    }
    cell(row.steps===''?'—':number(row.steps),'',columnLabels.steps);
    cell(row.training,'text',columnLabels.training);
    const td=cell('','actions'), button=document.createElement('button');
    button.type='button';button.textContent='Изменить';button.setAttribute('aria-label',`Изменить запись за ${date}`);
    button.onclick=()=>openDay(row.date);
    td.append(button);tbody.append(tr);
  }
  document.getElementById('count').textContent=records.length?`Дней в истории: ${records.length}`:'Нет записей';
  const empty=document.getElementById('empty');
  empty.hidden=visible>0;
  empty.textContent=records.length?'По запросу ничего не найдено.':'Пока нет записей. Добавьте первый день.';
  document.getElementById('norm-legend').hidden=!visible||!Norms.list().length;
  mode();renderToday();drawCharts();
}
async function request(url,options){const response=await fetch(url,options);if(response.status===401){location.assign('/login?next=/');throw new Error('Сессия истекла. Войдите снова.');}let data;try{data=await response.json();}catch{throw new Error('Не удалось прочитать ответ сервера. Повторите попытку.');}if(!response.ok){const error=new Error(data.message||'Не удалось сохранить.');error.code=data.error;throw error;}return data;}

/* Loads the history. A quiet refresh (returning to the page) leaves the form status alone;
   its response is dropped if a save landed meanwhile, so it can't roll the version back. */
async function refresh({initial=false,quiet=false}={}){
  const started=generation, retry=document.getElementById('retry');
  try{
    const data=await request('/api/entries');
    if(started!==generation)return;
    records=data.entries;version=data.version;render();
    retry.hidden=true;save.disabled=false;
    for(const id of ['chart-status','metrics-status'])document.getElementById(id).textContent='';
    if(initial&&records.some(r=>r.date===form.elements.date.value))loadDay(form.elements.date.value);
    else if(initial){loadPrev();status('Можно добавить запись.');}
    else if(!quiet)status('История обновлена. Введённые поля сохранены в форме.');
  }catch(error){
    const message=error instanceof TypeError?'Нет связи с сервером. Проверьте подключение.':error.message;
    if(!quiet||version===null){status(message,true);retry.hidden=version!==null;}
    for(const id of ['chart-status','metrics-status'])document.getElementById(id).textContent=message;
  }
}
form.elements.date.addEventListener('input',()=>{updateWeekday();updateNormHints();});
for(const key of normKeys)for(const prefix of ['','prev_'])form.elements[prefix+key].addEventListener('input',updateNormHints);
form.elements.date.addEventListener('change',()=>loadDay(form.elements.date.value));
document.getElementById('search').addEventListener('input',render);
document.getElementById('retry').onclick=()=>refresh({initial:true});
document.addEventListener('visibilitychange',()=>{
  if(document.visibilityState!=='visible')return;
  if(version!==null)refresh({quiet:true});
  if(programsVersion!==null&&!programsBusy)loadPrograms({quiet:true});
});
/* A record with the nutrition of one form section ('' or 'prev_'). */
function withNutrition(record,prefix){
  const missing=form.elements[prefix+'nutrition_missing'].checked;
  record.nutrition_status=missing?missingStatus:trackedStatus;
  for(const key of nutritionKeys)record[key]=missing?'':form.elements[prefix+key].value;
  return record;
}
const sameValue=(a,b)=>{const x=Norms.thousandths(a),y=Norms.thousandths(b);return x!==null&&y!==null?x===y:String(a??'').trim()===String(b??'').trim();};
const unchanged=record=>{const row=records.find(r=>r.date===record.date);return !!row&&['nutrition_status',...keys.slice(1)].every(key=>sameValue(row[key],record[key]));};
async function put(record){
  const data=await request('/api/entries/'+encodeURIComponent(record.date),{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({entry:record,version})});
  records=data.entries;version=data.version;return data.updated;
}
/* Saves the day, then the previous day's nutrition and steps, each only if it changed: every save keeps a
   history copy. The previous day's other fields come from the latest load, not from when it was shown. */
form.addEventListener('submit',async event=>{
  event.preventDefault();save.disabled=true;generation++;status('Сохранение…');
  const done=[];
  try{
    const day=withNutrition(Object.fromEntries(keys.map(key=>[key,form.elements[key].value])),'');
    const base=prevRow&&records.find(r=>r.date===prevRow.date);
    const prev=base?withNutrition(Object.fromEntries(keys.map(key=>[key,key==='steps'?form.elements.prev_steps.value:base[key]])),'prev_'):null;
    const writes=[day,prev].filter(record=>record&&!unchanged(record));
    if(!writes.length){status('Изменений нет.');return;}
    for(const record of writes)done.push(`${dotted(record.date)}: ${await put(record)?'изменения сохранены':'запись сохранена'}`);
    render();loadPrev();status(done.join('; ')+'.');
  }catch(error){
    if(done.length)render();
    status([...done,error instanceof TypeError?'Нет связи с сервером. Проверьте подключение и повторите сохранение.':error.message].join('; '),true);
  }finally{save.disabled=version===null;}
});
function drawCharts(){WeightChart.draw(records);ActivityCharts.draw(records);KeyMetrics.draw(records);}
const tabs=[document.getElementById('diary-tab'),document.getElementById('info-tab'),document.getElementById('metrics-tab'),document.getElementById('programs-tab')];
function selectTab(tab){for(const item of tabs){const active=item===tab;item.setAttribute('aria-selected',String(active));item.tabIndex=active?0:-1;document.getElementById(item.getAttribute('aria-controls')).hidden=!active;}drawCharts();}
for(const tab of tabs){tab.onclick=()=>selectTab(tab);tab.onkeydown=event=>{if(['ArrowLeft','ArrowRight','Home','End'].includes(event.key)){event.preventDefault();const next=event.key==='Home'?tabs[0]:event.key==='End'?tabs.at(-1):tabs[(tabs.indexOf(tab)+(event.key==='ArrowRight'?1:tabs.length-1))%tabs.length];selectTab(next);next.focus();}};}
/* Trainer programs ("Программа тренера" tab): the version in force today, every version, and the new-version form. */
const programForm=document.getElementById('program-form');
const programInput=(day,key)=>programForm.elements[`${key}-${day}`];
function programsStatus(text,{error=false,retry=false}={}){
  const el=document.getElementById('programs-status');
  el.textContent=text;el.classList.toggle('programs-error',error);el.setAttribute('role',error?'alert':'status');
  document.getElementById('programs-retry').hidden=!retry;
}
function buildProgramForm(){
  const body=document.getElementById('program-inputs');
  dayNames.forEach((name,day)=>{
    const tr=document.createElement('tr'), th=document.createElement('th');
    th.scope='row';th.textContent=name;tr.append(th);
    for(const key of normKeys){
      const td=document.createElement('td'), input=document.createElement('input');
      Object.assign(input,{name:`${key}-${day}`,type:'number',min:'0.001',step:'0.001',inputMode:'decimal',required:true});
      input.setAttribute('aria-label',`${columnLabels[key]}, ${name.toLowerCase()}`);
      td.append(input);tr.append(td);
    }
    const td=document.createElement('td');
    if(day>0){
      const copy=document.createElement('button');
      copy.type='button';copy.textContent=`Как в ${dayShort[day-1]}`;
      copy.setAttribute('aria-label',`${name}: скопировать значения предыдущего дня (${dayNames[day-1].toLowerCase()})`);
      copy.onclick=()=>{for(const key of normKeys)programInput(day,key).value=programInput(day-1,key).value;programDirty=true;};
      td.append(copy);
    }
    tr.append(td);body.append(tr);
  });
  programForm.elements.start_date.value=localISO(new Date());
  programForm.addEventListener('input',event=>{if(event.target.name!=='start_date')programDirty=true;});
  programForm.elements.start_date.addEventListener('change',prefillProgram);
  document.getElementById('programs-retry').onclick=()=>loadPrograms();
  renderPrograms();
}
/* The form starts as the version in force on its start date, until the user edits a value. */
function prefillProgram(){
  if(programDirty)return;
  const source=Norms.versionFor(programForm.elements.start_date.value);
  dayNames.forEach((_,day)=>{for(const key of normKeys)programInput(day,key).value=source?source.days[day][key]:'';});
  document.getElementById('program-prefill').textContent=source?`Заполнено по версии с ${dotted(source.start_date)}. Измените нужные значения.`:'Заполните все 21 значение: Б, Ж и У на каждый день недели.';
}
function renderPrograms(){
  const today=localISO(new Date()), list=Norms.list(), current=Norms.versionFor(today), loaded=programsVersion!==null;
  const upcoming=list.find(v=>v.start_date>today);
  document.getElementById('program-current-meta').textContent=!loaded?'':current?`Действует с ${dotted(current.start_date)}`:
    upcoming?`Действующей версии нет. Ближайшая начнёт действовать ${dotted(upcoming.start_date)}.`:'Нормы ещё не заданы. Добавьте первую версию ниже.';
  const body=document.getElementById('program-current');body.replaceChildren();
  document.getElementById('program-current-wrap').hidden=!current;
  if(current)current.days.forEach((norm,day)=>{
    const tr=document.createElement('tr'), th=document.createElement('th');
    th.scope='row';th.textContent=dayNames[day];tr.append(th);
    if(day===Norms.weekday(today)){tr.className='is-today';const mark=document.createElement('span');mark.className='visually-hidden';mark.textContent=', сегодня';th.append(mark);}
    for(const key of normKeys){const td=document.createElement('td');td.textContent=precise(norm[key]);tr.append(td);}
    body.append(tr);
  });
  const ul=document.getElementById('program-versions');ul.replaceChildren();
  for(const v of list.slice().reverse()){
    const next=Norms.nextVersion(v), li=document.createElement('li'), range=document.createElement('span');
    range.className='program-range';
    range.textContent=`с ${dotted(v.start_date)}`+(next?` по ${dotted(Norms.isoOf(Norms.dayNumber(next.start_date)-1))}`:'');
    li.append(range);
    if(v===current||v.start_date>today){const badge=document.createElement('span');badge.className='badge'+(v===current?'':' planned');badge.textContent=v===current?'действует':'запланирована';li.append(badge);}
    const remove=document.createElement('button');
    remove.type='button';remove.textContent='Удалить';remove.disabled=programsBusy;
    remove.setAttribute('aria-label',`Удалить версию с ${dotted(v.start_date)}`);
    remove.onclick=()=>deleteProgram(v);
    li.append(remove);ul.append(li);
  }
  document.getElementById('program-versions-empty').hidden=!loaded||list.length>0;
  document.getElementById('program-save').disabled=!loaded||programsBusy;
  prefillProgram();
}
function applyPrograms(data){
  Norms.set(data.programs);programsVersion=data.version;
  if(version!==null)render();else updateNormHints();
  renderPrograms();
}
/* A load is dropped if a create or delete started or finished meanwhile, so a stale
   quiet reload can't roll the list and its version back. */
async function loadPrograms({quiet=false}={}){
  const started=programsGeneration;
  if(!quiet)programsStatus('Загрузка программы…');
  try{
    const data=await request('/api/programs');
    if(started!==programsGeneration)return;
    applyPrograms(data);
    if(!quiet||document.getElementById('programs-status').classList.contains('programs-error'))programsStatus('');
  }catch(error){
    if(started!==programsGeneration)return;
    programsStatus(errorText(error),{error:true,retry:true});
  }
}
async function writePrograms(url,options,done){
  programsBusy=true;programsGeneration++;renderPrograms();programsStatus('Сохранение…');
  try{
    const data=await request(url,{...options,headers:{'Content-Type':'application/json'}});
    programsGeneration++;applyPrograms(data);programsStatus(done);return true;
  }catch(error){
    programsStatus(errorText(error),{error:true,retry:['conflict','not_found'].includes(error.code)});return false;
  }finally{programsGeneration++;programsBusy=false;renderPrograms();}
}
programForm.addEventListener('submit',async event=>{
  event.preventDefault();
  if(programsVersion===null||programsBusy)return;
  const start=programForm.elements.start_date.value;
  if(Norms.list().some(v=>v.start_date===start)){
    programsStatus(`Версия с ${dotted(start)} уже есть. Чтобы изменить её, удалите эту версию и сохраните заново.`,{error:true});return;
  }
  const ahead=Norms.dayNumber(start)-Norms.dayNumber(localISO(new Date()));
  if(Math.abs(ahead)>60&&!confirm(ahead<0?`Начать с ${dotted(start)}? Это пересчитает прошлые дни.`:
    `Начать с ${dotted(start)}? Версия начнёт действовать только через ${ahead} ${plural(ahead,'день','дня','дней')}.`))return;
  const program={start_date:start,days:dayNames.map((_,day)=>Object.fromEntries(normKeys.map(key=>[key,programInput(day,key).value])))};
  const wasDirty=programDirty;programDirty=true;
  const saved=await writePrograms('/api/programs',{method:'POST',body:JSON.stringify({program,version:programsVersion})},`Версия с ${dotted(start)} сохранена.`);
  programDirty=saved?false:wasDirty;
  if(saved)prefillProgram();
});
async function deleteProgram(v){
  const list=Norms.list(), previous=list[list.indexOf(v)-1];
  if(!confirm(`Удалить версию с ${dotted(v.start_date)}? ${previous?`Её дни будут сравниваться с версией с ${dotted(previous.start_date)}.`:'Её дни останутся без нормы.'}`))return;
  await writePrograms('/api/programs/'+encodeURIComponent(v.start_date),{method:'DELETE',body:JSON.stringify({version:programsVersion})},`Версия с ${dotted(v.start_date)} удалена.`);
  document.getElementById('program-versions-title').focus();
}
/* Theme switch: shows the theme in effect (saved choice, else the system's); a click saves the other one. */
const themeSwitch=document.getElementById('theme-switch'), systemDark=matchMedia('(prefers-color-scheme: dark)');
const darkTheme=()=>(document.documentElement.dataset.theme||(systemDark.matches?'dark':'light'))==='dark';
const syncTheme=()=>themeSwitch.setAttribute('aria-checked',String(darkTheme()));
themeSwitch.onclick=()=>{const next=darkTheme()?'light':'dark';document.documentElement.dataset.theme=next;try{localStorage.setItem('theme',next);}catch{}syncTheme();};
systemDark.addEventListener('change',syncTheme);
syncTheme();
new ResizeObserver(()=>drawCharts()).observe(document.getElementById('weight-plot'));
KeyMetrics.initLayout();
buildProgramForm();
refresh({initial:true});
loadPrograms();
