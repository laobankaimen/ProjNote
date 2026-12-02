import assert from 'node:assert/strict'
import { mkdtemp, readFile, writeFile, mkdir, symlink, rm } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import path from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { parse, compileScript } from '@vue/compiler-sfc'
import ts from 'typescript'
import { createRenderer, nextTick } from 'vue'

// Exercise real SFC handlers, rendered controls and delayed responses using
// temporary fixtures and an in-memory Vue renderer.
const webRoot=fileURLToPath(new URL('..',import.meta.url))
const temp=await mkdtemp(path.join(tmpdir(),'projnote-v07-'))
const transformed=new Set()
async function compile(relative){
 if(transformed.has(relative))return
 transformed.add(relative)
 const input=path.join(webRoot,relative),output=path.join(temp,relative.replace(/\.(vue|ts)$/,'.mjs'))
 await mkdir(path.dirname(output),{recursive:true})
 let source=await readFile(input,'utf8')
 if(relative.endsWith('.vue')){const {descriptor}=parse(source,{filename:input});source=compileScript(descriptor,{id:relative,inlineTemplate:true}).content}
 for(const match of [...source.matchAll(/(?:from\s*|import\s*)['"](\.[^'"]+)['"]/g)]){
  let target=path.posix.normalize(path.posix.join(path.posix.dirname(relative),match[1]))
  if(!/\.(vue|ts)$/.test(target))target+='.ts'
  await compile(target)
  source=source.replaceAll(`'${match[1]}'`,`'${match[1].replace(/\.(vue|ts)$/,'')}.mjs'`).replaceAll(`"${match[1]}"`,`"${match[1].replace(/\.(vue|ts)$/,'')}.mjs"`)
 }
 await writeFile(output,ts.transpileModule(source,{compilerOptions:{target:ts.ScriptTarget.ES2022,module:ts.ModuleKind.ESNext}}).outputText)
}
function storage(){const values=new Map();return {get length(){return values.size},key:i=>[...values.keys()][i],getItem:k=>values.get(k)||null,setItem:(k,v)=>values.set(k,v),removeItem:k=>values.delete(k)}}
globalThis.sessionStorage=storage();globalThis.localStorage=storage()
globalThis.window={addEventListener(){},removeEventListener(){},confirm:()=>true}
globalThis.Document=class {};globalThis.ShadowRoot=class {};globalThis.HTMLInputElement=class {}
globalThis.document={activeElement:null,visibilityState:'visible',addEventListener(){},removeEventListener(){}}
const node=(type='node')=>({type,tagName:type.toUpperCase(),children:[],parent:null,value:'',multiple:false,selectionStart:0,open:false,addEventListener(){},removeEventListener(){},setAttribute(){},removeAttribute(){},closest(){return null},querySelector(){return null},getRootNode(){return document},focus(){document.activeElement=this},showModal(){this.open=true},close(){this.open=false},get options(){return this.children.filter(c=>c.type==='option')}})
const renderer=createRenderer({createElement:node,createText:text=>({...node('text'),text}),createComment:text=>({...node('comment'),text}),insert(child,parent,anchor){child.parent=parent;const i=anchor?parent.children.indexOf(anchor):-1;if(i<0)parent.children.push(child);else parent.children.splice(i,0,child)},remove(child){if(child.parent)child.parent.children=child.parent.children.filter(n=>n!==child)},setText(n,text){n.text=text},setElementText(n,text){n.text=text;n.children=[]},parentNode:n=>n.parent,nextSibling(n){if(!n.parent)return null;return n.parent.children[n.parent.children.indexOf(n)+1]||null},patchProp(n,key,_previous,value){n[key]=value}})
function walk(n,predicate){if(predicate(n))return n;for(const child of n.children){const found=walk(child,predicate);if(found)return found}}
function text(n){return [n.text||'',...n.children.map(text)].join('')}
function key(properties={}){return {key:'Enter',isComposing:false,keyCode:13,ctrlKey:false,metaKey:false,altKey:false,shiftKey:false,defaultPrevented:false,preventDefault(){this.defaultPrevented=true},stopPropagation(){},...properties}}
async function settle(){for(let i=0;i<5;i++){await nextTick();await new Promise(resolve=>setImmediate(resolve))}}

globalThis.location={hash:'#/project-journal',protocol:'http:'}
const requests=[],member={id:'shared-01',name:'王工',enabled:true,project_ids:['p'],task_ids:[],version:4}
const oldMeeting={id:'meeting',title:'旧纪要',content:'旧正文必须保留',project_id:'p',meeting_date:'2026-12-01',version:2}
const record=(id,content=id)=>({id,content,type:'note',project_id:'p',occurred_at:'2026-12-02T03:00:00Z',attachments:[],tags:[],version:1})
let cursorFailure=false,holdMore=false,held,filtered=false
function response(data,status=200){return new Response(JSON.stringify(status<400?{data}:{error:{code:'test',message:'加载失败'}}),{status,headers:{'Content-Type':'application/json'}})}
globalThis.fetch=async(url,options={})=>{
 const body=options.body?JSON.parse(options.body):undefined;requests.push({url,method:options.method||'GET',body});const u=new URL(url,'http://127.0.0.1'),path=u.pathname
 if(path==='/api/members')return options.method==='POST'?response({...member,...body},201):response({items:[member],total:1})
 if(path==='/api/projects/p/members')return response({items:[member],total:1})
 if(path==='/api/projects/p/tree')return response({items:[],total:0})
 if(path==='/api/projects')return options.method==='POST'?response({id:'new-project',...body,version:1},201):response({items:[{id:'p',name:'项目',status:'active'}],total:1})
 if(path==='/api/team-daily-entries')return options.method==='POST'?response({id:'team',...body,version:1},201):response({items:[],total:0})
 if(path==='/api/project-daily-logs/generate')return response({project_id:'p',period_type:body.period_type,log_date:body.period_type==='week'?'2026-11-30':'2026-12-01',content:'项目周期汇总正文',source_snapshot:{team_entries:[]}})
 if(path==='/api/project-daily-logs')return options.method==='POST'?response({id:'report',...body,version:1},201):response({items:[],total:0})
 if(path==='/api/meeting-minutes')return response({items:[oldMeeting],total:1})
 if(path==='/api/meeting-minutes/meeting')return response(oldMeeting)
 if(path.endsWith('/history'))return response({items:[],total:0})
 if(path==='/api/records'){
  if(u.searchParams.get('cursor')){if(holdMore)return new Promise(resolve=>held=resolve);if(cursorFailure)return response(null,500);return response({items:[record('r1'),record('r2')],total:2,next_cursor:''})}
  filtered=!!u.searchParams.get('type');return response({items:[record(filtered?'filtered':'r1')],total:filtered?1:2,next_cursor:filtered?'':'next'})
 }
 if(path==='/api/trash')return response({items:[{id:'trash',entity_type:'records',content:'删除项',version:3}],total:1})
 if(path==='/api/trash/records/trash/purge')return response({deleted:true,freed_attachment_bytes:10})
 if(path==='/api/projects/p/work-ledger')return response({items:[{id:'work',source:'local',log_date:'2026-12-01',date_to:'2026-12-31',period_type:'month',person_name:'王工',content:'本月成果',version:1}],total:1,legacy_people:['历史人员']})
 throw Error('Unexpected request '+url)
}
let app
try{
 await symlink(path.join(webRoot,'node_modules'),path.join(temp,'node_modules'),'dir')
 const names=['ProjectJournalPage','ProjectsPage','MembersPage','MeetingMinutesPage','RecordsPage','TrashPage','WorkLedgerPage']
 for(const name of names)await compile(`src/pages/${name}.vue`)
 const {ui}=await import(pathToFileURL(path.join(temp,'src/api.mjs')).href);ui.projects=[{id:'p',name:'项目',status:'active'}];ui.projectsLoaded=true;ui.datasetId='v07-regression'
 let root
 async function mount(name,props={}){app?.unmount();root=node('root');const {default:component}=await import(pathToFileURL(path.join(temp,`src/pages/${name}.mjs`)).href);app=renderer.createApp(component,{revision:0,...props});app.mount(root);await settle()}
 const button=name=>walk(root,n=>n.tagName==='BUTTON'&&text(n).trim()===name)
 const update=(control,value)=>control['onUpdate:modelValue'](value)
 await mount('ProjectJournalPage')
 const cycle=walk(root,n=>n['aria-label']==='项目日志周期');update(cycle,'week');await settle();await button('生成项目日志').onClick();await settle()
 assert.equal(requests.findLast(r=>r.url==='/api/project-daily-logs/generate').body.period_type,'week')
 await button('保存日志').onClick();await settle();assert.equal(requests.findLast(r=>r.url==='/api/project-daily-logs'&&r.method==='POST').body.period_type,'week')
 update(cycle,'month');await settle();await button('为成员填写').onClick();await settle()
 const entry=walk(root,n=>n.type==='dialog'&&text(n).includes('填写人员工作记录'))||walk(root,n=>n.type==='dialog'&&text(n).includes('人员姓名'))
 assert.ok(text(entry).includes('后续计划'),'monthly entry is not labelled tomorrow')
 const person=walk(entry,n=>n.type==='select'&&n.children.some(o=>o.value===member.id));assert.ok(person);person.onChange({target:{value:member.id}})
 update(walk(entry,n=>n.type==='textarea'), '月度产出');await settle();assert.equal(requests.filter(r=>r.method==='POST'&&r.url==='/api/team-daily-entries').length,0)
 await walk(entry,n=>n.type==='form').onSubmit(key());await settle()
 const body=requests.findLast(r=>r.method==='POST'&&r.url==='/api/team-daily-entries').body;assert.equal(body.period_type,'month');assert.equal(body.member_id,member.id)
 await mount('ProjectsPage');await button('新建项目').onClick();await settle()
 const projectDialog=walk(root,n=>n.type==='dialog'&&text(n).includes('新建项目'))
 const memberLabel=walk(projectDialog,n=>n.type==='label'&&text(n).includes('王工'))
 const checkbox=walk(memberLabel,n=>n.type==='checkbox');checkbox.onChange({target:{checked:true}})
 update(walk(projectDialog,n=>n.type==='input'&&n.placeholder==='例如：厂区设备改造'),'新项目');await settle()
 assert.equal(requests.filter(r=>r.method==='POST'&&r.url==='/api/projects').length,0)
 await walk(projectDialog,n=>n.type==='form').onSubmit(key());await settle()
 assert.deepEqual(requests.findLast(r=>r.method==='POST'&&r.url==='/api/projects').body.member_ids,[member.id])
 await mount('MembersPage');await button('新增成员').onClick();await settle()
 let dialog=walk(root,n=>n.type==='dialog');update(walk(dialog,n=>n.type==='input'&&String(n.maxlength)==='100'),'新共享人员');await settle()
 assert.equal(requests.filter(r=>r.method==='POST'&&r.url==='/api/members').length,0)
 await walk(dialog,n=>n.type==='form').onSubmit(key());await settle();assert.equal(requests.findLast(r=>r.method==='POST'&&r.url==='/api/members').body.name,'新共享人员')
 await mount('MeetingMinutesPage');await button('新建纪要').onClick();await settle()
 let content=walk(root,n=>n.id==='meeting-content');assert.ok(content.value.includes('## 会议议题')&&content.value.includes('## 会议决议')&&content.value.includes('负责人'))
 await walk(root,n=>n.type==='button'&&text(n).includes('旧纪要')).onClick();await settle();content=walk(root,n=>n.id==='meeting-content');assert.equal(content.value,oldMeeting.content)
 window.confirm=()=>false;await button('套用纪要格式').onClick();await settle();assert.equal(content.value,oldMeeting.content)
 window.confirm=()=>true
 await mount('RecordsPage');assert.ok(!text(root).includes('下一页'));assert.ok(text(root).includes('r1'))
 update(walk(root,n=>n['aria-label']==='搜索记录'),'尚未查询的文字');await settle()
 cursorFailure=true;await button('加载更早的记录').onClick();await settle();assert.ok(text(root).includes('r1'));assert.ok(text(root).includes('加载失败'));assert.ok(!requests.findLast(r=>r.url.startsWith('/api/records?')).url.includes('q='),'typing before Query cannot mix cursor filters')
 cursorFailure=false;await button('加载更早的记录').onClick();await settle();assert.ok(text(root).includes('r2'));assert.equal(text(root).split('查看详情').length-1,2,'overlapping cursor rows are deduplicated')
 await mount('RecordsPage');holdMore=true;const pending=button('加载更早的记录').onClick();await settle()
 update(walk(root,n=>n['aria-label']==='记录类型'),'note');await settle();assert.ok(text(root).includes('filtered'))
 held(response({items:[record('obsolete')],total:5,next_cursor:''}));await pending;await settle();holdMore=false;assert.ok(!text(root).includes('obsolete'),'old cursor response cannot pollute a new filter')
 await mount('TrashPage');await button('永久删除').onClick();await settle();dialog=walk(root,n=>n.type==='dialog')
 assert.ok(button('确认永久删除').disabled);assert.ok(text(dialog).includes('旧备份和审计历史'))
 await button('取消').onClick();await settle();assert.equal(requests.filter(r=>r.url.endsWith('/purge')).length,0)
 await button('永久删除').onClick();await settle();dialog=walk(root,n=>n.type==='dialog');update(walk(dialog,n=>n.type==='input'),'永久删除');await settle();await walk(dialog,n=>n.type==='form').onSubmit(key());await settle()
 assert.deepEqual(requests.findLast(r=>r.url.endsWith('/purge')).body,{version:3,confirmation:'永久删除'})
 await mount('WorkLedgerPage',{initialProject:'p'});assert.ok(text(root).includes('本月成果'))
 let link=walk(root,n=>n.type==='a'&&text(n).includes('导出完整列表'))
 assert.ok(!link.href.includes('limit=')&&!link.href.includes('offset='),'export is the complete applied query')
 const filter=walk(root,n=>n.type==='form'),labels=filter.children.filter(n=>n.type==='label');update(walk(labels[0],n=>n.type==='select'),'project');await settle();await filter.onSubmit(key());await settle()
 link=walk(root,n=>n.type==='a'&&text(n).includes('导出完整列表'));assert.ok(link.href.includes('scope=project'));assert.ok(!link.href.includes('member_id='))
 console.log('PASS: real SFC report periods and stable-person saves, shared member/project creation, structured meetings with old-body protection, continuous record append/dedup/retry/filter races, explicit permanent-delete confirmation, full scoped ledger export (in-memory Vue renderer)')
}finally{try{app?.unmount()}catch{}await rm(temp,{recursive:true,force:true})}
