const form=document.getElementById('entry'), statusEl=document.getElementById('status'), save=document.getElementById('save');
const keys=['date','weight','calories','protein','fat','carbs','steps','training'];
const nutritionKeys=['calories','protein','fat','carbs'];
const missingStatus='missing', trackedStatus='tracked';
const statusLabels={tracked:'Учтено',missing:'Нет данных, вероятен перебор'};
const columnLabels={weight:'Вес, кг',calories:'ккал',protein:'Белки, г',fat:'Жиры, г',carbs:'Углеводы, г',steps:'Шаги',training:'Тренировка'};
let records=[], version=null, generation=0;

const localISO=d=>`${d.getFullYear()}-${String(d.getMonth()+1).padStart(2,'0')}-${String(d.getDate()).padStart(2,'0')}`;
const dotted=iso=>iso.split('-').reverse().join('.');
const longDate=iso=>new Intl.DateTimeFormat('ru-RU',{weekday:'long',day:'numeric',month:'long',timeZone:'UTC'}).format(new Date(iso+'T12:00:00Z'));
const precise=value=>Number(value).toLocaleString('ru-RU',{maximumFractionDigits:3});
const number=(value,digits=0)=>Number(value).toLocaleString('ru-RU',{minimumFractionDigits:digits,maximumFractionDigits:digits});

function nutritionMode(){const missing=form.elements.nutrition_missing.checked;for(const key of nutritionKeys){form.elements[key].disabled=missing;form.elements[key].required=!missing;}document.getElementById('nutrition-note').hidden=!missing;}
form.elements.nutrition_missing.addEventListener('change',nutritionMode);
form.elements.date.value=localISO(new Date());
function status(text,error=false){statusEl.textContent=text;statusEl.classList.toggle('error',error);statusEl.setAttribute('role',error?'alert':'status');}
function updateWeekday(){const value=form.elements.date.value;const date=new Date(value+'T12:00:00Z');const weekday=value&&Number.isFinite(date.getTime())?new Intl.DateTimeFormat('ru-RU',{weekday:'long',timeZone:'UTC'}).format(date):'';document.getElementById('date-weekday').textContent=weekday?weekday[0].toUpperCase()+weekday.slice(1):'';}
updateWeekday();
function mode(){
  updateWeekday();
  const current=form.elements.date.value, exists=records.some(r=>r.date===current);
  document.getElementById('mode').textContent=exists?'Редактирование сохранённого дня':'Новая запись';
  save.textContent=exists?'Сохранить изменения':'Сохранить день';
  for(const tr of document.getElementById('history').rows){const editing=tr.dataset.date===current;tr.classList.toggle('is-editing',editing);if(editing)tr.setAttribute('aria-current','true');else tr.removeAttribute('aria-current');}
}
function loadDay(date){const row=records.find(r=>r.date===date);for(const key of keys.slice(1))form.elements[key].value=row?row[key]:'';form.elements.nutrition_missing.checked=row?.nutrition_status===missingStatus;nutritionMode();mode();status(row?'Запись загружена. Измените поля и сохраните.':'Заполните показатели за выбранную дату.');}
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
    else for(const key of nutritionKeys)cell(row[key]===''?'—':precise(row[key]),'',columnLabels[key]);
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
  mode();renderToday();drawCharts();
}
async function request(url,options){const response=await fetch(url,options);if(response.status===401){location.assign('/login?next=/');throw new Error('Сессия истекла. Войдите снова.');}let data;try{data=await response.json();}catch{throw new Error('Не удалось прочитать ответ сервера. Повторите попытку.');}if(!response.ok)throw new Error(data.message||'Не удалось сохранить.');return data;}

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
    else if(initial)status('Можно добавить запись.');
    else if(!quiet)status('История обновлена. Введённые поля сохранены в форме.');
  }catch(error){
    const message=error instanceof TypeError?'Нет связи с сервером. Проверьте подключение.':error.message;
    if(!quiet||version===null){status(message,true);retry.hidden=version!==null;}
    for(const id of ['chart-status','metrics-status'])document.getElementById(id).textContent=message;
  }
}
form.elements.date.addEventListener('input',updateWeekday);
form.elements.date.addEventListener('change',()=>loadDay(form.elements.date.value));
document.getElementById('search').addEventListener('input',render);
document.getElementById('retry').onclick=()=>refresh({initial:true});
document.addEventListener('visibilitychange',()=>{if(document.visibilityState==='visible'&&version!==null)refresh({quiet:true});});
form.addEventListener('submit',async event=>{
  event.preventDefault();save.disabled=true;generation++;status('Сохранение…');
  const record=Object.fromEntries(keys.map(key=>[key,form.elements[key].value]));
  record.nutrition_status=form.elements.nutrition_missing.checked?missingStatus:trackedStatus;
  if(form.elements.nutrition_missing.checked)for(const key of nutritionKeys)record[key]='';
  try{
    const data=await request('/api/entries/'+encodeURIComponent(record.date),{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify({entry:record,version})});
    records=data.entries;version=data.version;render();
    status(`${dotted(record.date)}: ${data.updated?'изменения сохранены':'запись сохранена'}.`);
  }catch(error){status(error instanceof TypeError?'Нет связи с сервером. Проверьте подключение и повторите сохранение.':error.message,true);}
  finally{save.disabled=version===null;}
});
function drawCharts(){WeightChart.draw(records);ActivityCharts.draw(records);KeyMetrics.draw(records);}
const tabs=[document.getElementById('diary-tab'),document.getElementById('info-tab'),document.getElementById('metrics-tab')];
function selectTab(tab){for(const item of tabs){const active=item===tab;item.setAttribute('aria-selected',String(active));item.tabIndex=active?0:-1;document.getElementById(item.getAttribute('aria-controls')).hidden=!active;}drawCharts();}
for(const tab of tabs){tab.onclick=()=>selectTab(tab);tab.onkeydown=event=>{if(['ArrowLeft','ArrowRight','Home','End'].includes(event.key)){event.preventDefault();const next=event.key==='Home'?tabs[0]:event.key==='End'?tabs.at(-1):tabs[(tabs.indexOf(tab)+(event.key==='ArrowRight'?1:tabs.length-1))%tabs.length];selectTab(next);next.focus();}};}
/* Theme switch: shows the theme in effect (saved choice, else the system's); a click saves the other one. */
const themeSwitch=document.getElementById('theme-switch'), systemDark=matchMedia('(prefers-color-scheme: dark)');
const darkTheme=()=>(document.documentElement.dataset.theme||(systemDark.matches?'dark':'light'))==='dark';
const syncTheme=()=>themeSwitch.setAttribute('aria-checked',String(darkTheme()));
themeSwitch.onclick=()=>{const next=darkTheme()?'light':'dark';document.documentElement.dataset.theme=next;try{localStorage.setItem('theme',next);}catch{}syncTheme();};
systemDark.addEventListener('change',syncTheme);
syncTheme();
new ResizeObserver(()=>drawCharts()).observe(document.getElementById('weight-plot'));
KeyMetrics.initLayout();
refresh({initial:true});
