// Local review workbook. Decisions are explicitly saved and exchanged as files.
window.createFeatureReview = function({esc,btn,link,strip,block,intro,tag,download,csvText,render,refocus,allowedPage,enabled,question}) {
 const rows=window.client2Register||[]
 const byId=new Map(rows.map(r=>[r.id,r]))
 const phases=['Initial release','Later release','Longer term','Deferred','Retired']
 const choices=['Unreviewed',...phases,'Discuss']
 const priorities=['Essential','High','Medium','Optional']
 const filters={search:'',area:'All areas',release:'All releases',coverage:'Any coverage',carry:'All Client1 paths',decision:'All decisions'}
 const book=new Map()
 const info={selected:'',message:'',unsaved:false,draft:null,expanded:false}
 const decision=r=>book.get(r.id)?.decision||'Unreviewed'
 const priority=r=>book.get(r.id)?.priority||r.priority
 const pending=r=>decision(r)==='Unreviewed'&&r.phase!=='Retired'
 const release=r=>phases.includes(decision(r))?decision(r):r.phase
 const proposedCount=()=>rows.filter(r=>release(r)==='Initial release').length
 const label=r=>r.id+' · '+r.title
 const dependencyIds=r=>r.deps==='—'?[]:r.deps.split(', ')
 function conflicts(r){
  if(release(r)==='Deferred'||release(r)==='Retired')return []
  return dependencyIds(r).map(id=>byId.get(id)).filter(d=>d&&phases.indexOf(release(d))>phases.indexOf(release(r)))
 }
 function select(title,k,values,selected){
  return '<label class="entry">'+title+'<select data-review="'+k+'">'+values.map(v=>'<option '+(v===selected?'selected':'')+'>'+esc(v)+'</option>').join('')+'</select></label>'
 }
 const ids=(key,first)=>[first,...new Set(rows.map(r=>r[key]).sort())]
 function matches(){
  return rows.filter(r=>(filters.area==='All areas'||filters.area===r.area)&&
   (filters.release==='All releases'||filters.release===release(r))&&
   (filters.coverage==='Any coverage'||filters.coverage===r.coverage)&&
   (filters.carry==='All Client1 paths'||filters.carry===r.carry)&&
   (filters.decision==='All decisions'||(filters.decision==='Dependency conflicts'?conflicts(r).length:filters.decision===decision(r)))&&
   [r.id,r.title,r.area,r.source,r.req,r.access,r.api,r.test,r.question,r.deps,book.get(r.id)?.note].join(' ').toLowerCase().includes(filters.search.trim().toLowerCase()))
 }
 function inputDraft(r){
  return {decision:decision(r),priority:priority(r),note:book.get(r.id)?.note||''}
 }
 function choose(id){
  if(!byId.has(id))return
  info.selected=id;info.draft=inputDraft(byId.get(id));info.unsaved=false
 }
 function screenLink(r){
  if(r.screen==='—')return '<span class="quiet">No mockup yet</span>'
  if(!enabled(r.screen))return '<span class="quiet">Disabled in Club features</span>'
  if(!allowedPage(r.screen))return '<span class="quiet">Select '+(['leader','field'].includes(r.screen)?'Assigned leader':'an authorised workspace')+' in Access preview to try this.</span>'
  const args=new URLSearchParams(location.hash.slice(1))
  args.set('start',r.screen);args.delete('feature');args.delete('trip')
  return '<a class="download" href="trip-manager.html#'+esc(args.toString())+'" target="_blank" rel="noopener">Open '+(r.coverage==='Partial'?'related example':'mockup')+' ↗</a>'
 }
 function summary(){
  const reviewed=rows.filter(r=>r.phase!=='Retired'&&decision(r)!=='Unreviewed').length
  const count=rows.filter(r=>r.phase!=='Retired').length
  const needs=rows.filter(r=>conflicts(r).length).length
  return '<div class="reviewstats"><div><strong>'+reviewed+' / '+count+'</strong><span>Reviewed · '+rows.filter(r=>decision(r)==='Discuss').length+' to discuss</span><progress max="'+count+'" value="'+reviewed+'" aria-label="Active features reviewed"></progress></div><div><strong>'+proposedCount()+'</strong><span>Initial release, including proposals</span></div><div><strong>'+rows.filter(r=>r.coverage==='Gap').length+'</strong><span>Mockup gaps</span></div><div><strong>'+needs+'</strong><span>Dependency conflicts</span></div></div>'
 }
 function detail(r){
  const d=info.draft
  const dep=dependencyIds(r).map(id=>btn('review:view:'+id,esc(label(byId.get(id))),'link')).join('')||'No feature prerequisites'
  const blocked=conflicts(r)
  const section=(title,s)=>'<div class="reviewfact"><h3>'+title+'</h3>'+s+'</div>'
  return block('',btn('review:list','← Back to results','link')+
   '<div class="reviewtitle" tabindex="-1"><small>'+r.id+' · '+r.area+'</small><h2>'+esc(r.title)+'</h2></div>'+
   strip(tag(r.phase)+tag(r.priority)+tag(r.coverage,r.coverage!=='Interactive')+screenLink(r))+
   '<div class="reviewcolumns"><div>'+
   section('Requirements',esc(r.req))+section('Acceptance check',esc(r.test))+
   section('Access and restrictions',esc(r.access))+
   section('API review',esc(r.api))+
   section('Client1 assessment','<strong>'+esc(r.carry)+'</strong>'+(r.source==='—'?'<p>No equivalent current screen identified.</p>':'<p>Under <code>client1/views/</code></p>'+r.source.split(' ').map(v=>'<code>'+esc(v)+'</code>').join(' · ')))+
   section('Dependencies','<div class="depbuttons">'+dep+'</div>')+
   (blocked.length?'<p class="attentionbox" role="status">Scheduled later than this feature · '+blocked.map(x=>x.id).join(', ')+'</p>':'')+
   section('Delivery status',r.phase==='Retired'?'Previously retired. No Client2 work proposed.':'Production acceptance pending. Mockup coverage describes design examples only.')+'</div>'+
   '<div class="decisionbox"><h3>Owner review</h3><p>'+esc(r.question)+'</p>'+
   (r.phase==='Retired'?hintText('Historical record. This feature is excluded from the review queue.'):
   select('Release decision','answer',choices,d.decision)+select('Priority','rank',priorities,d.priority)+
   '<label class="entry">Answer or decision notes<textarea data-review="note" maxlength="1500" rows="4" placeholder="Record the scope, exceptions or unresolved question.">'+esc(d.note)+'</textarea></label>'+
   hintText('Use Discuss to flag an open question. Saving updates this review session only.')+
   strip(btn('review:next','Save and next','primary')+btn('review:save','Save','minorbtn')+btn('review:reset','Undo edits','link')))+
   '<div class="reviewstatus" role="status">'+esc(info.message)+'</div></div></div>')
 }
 const hintText=s=>'<p class="hintline">'+s+'</p>'
 function results(){
  const visible=matches()
  const groups=phases.filter(p=>visible.some(r=>release(r)===p))
  return '<p class="hintline" role="status">'+visible.length+' of '+rows.length+' features · Select a row to review requirements and release scope.</p>'+
   (groups.map(p=>block(p+' · '+visible.filter(r=>release(r)===p).length,visible.filter(r=>release(r)===p).map(r=>
    btn('review:view:'+r.id,'<span><small>'+r.id+' · '+esc(r.area)+'</small><b>'+esc(r.title)+'</b><small>'+esc(r.carry)+' · '+esc(r.coverage)+' mockup</small></span><span class="reviewbadges">'+tag(priority(r))+tag(conflicts(r).length?'Check dependencies':r.phase==='Retired'?'Retired':decision(r),pending(r)||!!conflicts(r).length)+'</span><span aria-hidden="true">›</span>','reviewrow')
   ).join(''))).join('')||block('No matching features',btn('review:clear','Clear filters','minorbtn')))
 }
 function files(){
  const snapshot=rows.filter(r=>book.has(r.id)).map(r=>({id:r.id,...book.get(r.id)}))
  const data=JSON.stringify({format:'client2-review-1',items:snapshot},null,2)
  const csv=csvText([['ID','Feature','Area','Proposed release','Proposed priority','Decision','Review priority','Notes','Dependencies','Conflicts','Client1','Mockup','Question','API review'],...rows.map(r=>[r.id,r.title,r.area,r.phase,r.priority,decision(r),priority(r),book.get(r.id)?.note||'',r.deps,conflicts(r).map(x=>x.id).join(', '),r.carry,r.coverage,r.question,r.api])])
  return block('Keep your review',hintText('Save each feature first. Download JSON before reloading or closing the page. Import it later to resume. CSV includes all proposals and saved decisions. Use fictional examples only.')+
   strip(download('client2-review.json','application/json',data,'Download review JSON')+download('client2-decisions.csv','text/csv','\uFEFF'+csv,'Export decisions CSV')+
   '<label class="entry">Resume from JSON<input type="file" accept=".json,application/json" data-review="import"></label>')+'<div class="importstatus" role="alert"></div>')
 }
 function page(){
  if(!rows.length)return block('Register unavailable',hintText('Keep feature-register.js beside trip-manager.html and reload this page.'))
  const current=byId.get(info.selected)
  return '<div class="reviewbook">'+intro('Feature catalogue','Client2 replaces Client1 and ships with the required API changes. Review the proposed features and priorities for each release.')+
   (current?detail(current):summary()+
   strip(btn('review:start','Review next feature','primary',rows.some(pending)?'':'disabled')+btn('review:discuss','Open questions','minorbtn')+btn('review:blocked','Check dependencies','minorbtn')+link('guide','Design system'))+
   (info.message?'<p role="status" class="feedback">'+esc(info.message)+'</p>':'')+
   block('Find a feature','<div class="reviewfilters"><label class="entry">Search<input type="search" data-review="search" value="'+esc(filters.search)+'" placeholder="ID, feature, grant or question"></label>'+
    select('Area','area',ids('area','All areas'),filters.area)+select('Release','release',['All releases',...phases],filters.release)+
    select('Client1','carry',ids('carry','All Client1 paths'),filters.carry)+select('Mockup','coverage',ids('coverage','Any coverage'),filters.coverage)+
    select('Review status','decision',['All decisions','Dependency conflicts',...choices],filters.decision)+'</div>'+
    strip(btn('review:clear','Clear filters','link')+btn('review:savefile','Save or resume review','link')))+
   '<div class="reviewresults">'+results()+'</div>')+files()+'</div>'
 }
 function refresh(){
  render()
  window.scrollTo(0,0)
  refocus(info.selected?'.reviewtitle':'[data-review=search]')
 }
 function clear(){
  Object.assign(filters,{search:'',area:'All areas',release:'All releases',coverage:'Any coverage',carry:'All Client1 paths',decision:'All decisions'})
 }
 function action(a){
  const [,key,id]=a.split(':')
  const current=byId.get(info.selected)
  info.message=''
  switch(key){
   case 'view':choose(id);break
   case 'list':info.selected='';break
   case 'clear':clear();break
   case 'discuss':clear();filters.decision='Discuss';break
   case 'blocked':clear();filters.decision='Dependency conflicts';break
   case 'start':{
    const r=matches().find(pending)||rows.find(pending)
    if(r)choose(r.id)
    break
   }
   case 'savefile':document.querySelector('[data-review=import]').closest('.block').scrollIntoView({block:'center'});return
   case 'reset':choose(current.id);break
   case 'next':case 'save':{
    if(info.draft.decision==='Unreviewed'){
     info.message='Choose a release, defer the feature or mark it for discussion.'
     document.querySelector('.reviewstatus').textContent=info.message;refocus('[data-review=answer]');return
    }
    const pool=matches()
    book.set(current.id,{...info.draft})
    info.unsaved=false
    info.message=current.id+' saved in this session.'
    if(key==='next'){
     const idx=pool.indexOf(current)
     const next=pool.slice(idx+1).concat(pool.slice(0,idx+1)).find(pending)
     if(next)choose(next.id)
     else{info.selected='';info.message+=' No unreviewed features remain in this selection.'}
    }
    break
   }
  }
  refresh()
 }
 function input(el){
  const key=el.dataset.review
  if(key==='search'){
   filters.search=el.value;document.querySelector('.reviewresults').innerHTML=results();return
  }
  if(['answer','rank','note'].includes(key)){
   info.draft[{answer:'decision',rank:'priority',note:'note'}[key]]=el.value
   info.unsaved=true
   document.querySelector('.reviewstatus').textContent='Unsaved edits'
   return
  }
  if(key==='import'){restore(el);return}
  filters[key]=el.value;render();refocus('[data-review="'+key+'"]')
 }
 async function restore(el){
  const file=el.files[0]
  if(!file)return
  const status=document.querySelector('.importstatus')
  status.textContent=''
  try{
   if(file.size>500000)throw Error()
   const data=JSON.parse(await file.text())
   if(data?.format!=='client2-review-1'||!Array.isArray(data.items)||!data.items.length)throw Error()
   const next=new Map()
   for(const d of data.items){
    const r=byId.get(d.id)
    if(!r||r.phase==='Retired'||next.has(d.id)||!choices.slice(1).includes(d.decision)||!priorities.includes(d.priority)||typeof d.note!=='string'||d.note.length>1500)throw Error()
    next.set(d.id,{decision:d.decision,priority:d.priority,note:d.note})
   }
   if(!el.isConnected)return
   question('Resume this review?',next.size+' saved decisions will replace the current session, including any unsaved edits.','Resume',()=>{
    book.clear();for(const [id,r] of next)book.set(id,r)
    clear();info.selected='';info.unsaved=false;info.message='Restored '+next.size+' decisions.';refresh()
   })
  }catch{status.textContent='Choose a valid, non-empty Client2 review JSON file. The current review is unchanged.'}
  el.value=''
 }
 return {page,action,input,choose,dirty:()=>info.unsaved,discard:()=>{if(info.selected)choose(info.selected)}}
}
