#!/usr/bin/env python3
"""CNABTrace: local-only synthetic research harness, NOT a production integration."""
import argparse, base64, csv, hashlib, html, io, json, os, re, shutil, sqlite3, subprocess, tempfile, threading, time, zipfile
from datetime import datetime, timezone
from email import policy
from email.message import EmailMessage
from email.parser import BytesParser
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path, PurePosixPath
from urllib.parse import urlparse, parse_qs, quote
from urllib.request import urlopen
from html.parser import HTMLParser
ROOT=Path(__file__).resolve().parent
OUT=ROOT/'output'
MAX_BYTES=8*1024*1024
MARKER='SYNTHETIC TRACE 0042'

def dump(x): return json.dumps(x,ensure_ascii=False,sort_keys=True)
def sha(b): return hashlib.sha256(b).hexdigest()
def write_json(p,x): p.parent.mkdir(parents=True,exist_ok=True); p.write_text(json.dumps(x,ensure_ascii=False,indent=2)+'\n')
def now(): return datetime.now(timezone.utc).isoformat()

class VisibleText(HTMLParser):
    def __init__(self): super().__init__(); self.parts=[]; self.hidden=0
    def handle_starttag(self,t,a):
        if t in ('script','style'): self.hidden+=1
    def handle_endtag(self,t):
        if t in ('script','style') and self.hidden: self.hidden-=1
    def handle_data(self,d):
        if not self.hidden and d.strip(): self.parts.append(d.strip())

def extract(name,b,depth=0):
    """Bounded extractor demonstration. No shell interpolation, network, macro or formula execution."""
    rec={'name':name,'sha256':sha(b),'bytes':len(b),'state':'EXTRACTED','segments':[],'children':[],'warnings':[]}
    def add(locator,text,method='parser'): rec['segments'].append({'locator':locator,'text':str(text),'method':method})
    def partial(reason): rec['state']='PARTIAL'; rec['warnings'].append(reason)
    def blocked(reason): rec['state']='BLOCKED'; rec['warnings'].append(reason)
    ext=Path(name).suffix.lower()
    if len(b)>MAX_BYTES or depth>3: blocked('size or recursion budget'); return rec
    try:
        if b.startswith(b'%PDF'):
            from pypdf import PdfReader
            pdf=PdfReader(io.BytesIO(b))
            if pdf.is_encrypted: blocked('encrypted PDF'); return rec
            for i,p in enumerate(pdf.pages[:50],1):
                text=p.extract_text() or ''
                if text.strip(): add(f'page:{i}',text)
                else: partial(f'page {i}: no text layer; OCR required')
            if len(pdf.pages)>50: partial('page budget')
        elif b.startswith(b'PK\x03\x04'):
            with zipfile.ZipFile(io.BytesIO(b)) as z:
                entries=z.infolist()
                if len(entries)>100 or sum(x.file_size for x in entries)>MAX_BYTES: blocked('archive budget'); return rec
                names=[x.filename for x in entries]
                if len(set(names))!=len(names): blocked('duplicate archive members'); return rec
                for x in entries:
                    path=PurePosixPath(x.filename)
                    if path.is_absolute() or '..' in path.parts or '\\' in x.filename or ':' in x.filename or (x.external_attr>>16)&0o170000==0o120000 or x.flag_bits&1:
                        blocked('unsafe or encrypted member'); return rec
                # OOXML: read text/values without running office or macros. This is deliberately a partial coverage parser.
                from xml.etree import ElementTree as ET
                if '[Content_Types].xml' in names and 'word/document.xml' in names:
                    for p in [n for n in names if re.fullmatch(r'word/(document|header\d+|footer\d+|footnotes|endnotes|comments)\.xml',n)]:
                        tree=ET.fromstring(z.read(p)); ns={'w':'http://schemas.openxmlformats.org/wordprocessingml/2006/main'}
                        for i,para in enumerate(tree.findall('.//w:p',ns),1):
                            val=''.join(t.text or '' for t in para.findall('.//w:t',ns))
                            if val: add(f'{p}:paragraph:{i}',val)
                    if any(n.startswith('word/media/') for n in names): partial('embedded media needs separate extraction')
                elif '[Content_Types].xml' in names and 'xl/workbook.xml' in names:
                    ns={'s':'http://schemas.openxmlformats.org/spreadsheetml/2006/main'}
                    shared=[]
                    if 'xl/sharedStrings.xml' in names:
                        tree=ET.fromstring(z.read('xl/sharedStrings.xml'))
                        shared=[''.join(t.text or '' for t in si.findall('.//s:t',ns)) for si in tree.findall('s:si',ns)]
                    for p in sorted(n for n in names if re.fullmatch(r'xl/worksheets/sheet\d+\.xml',n)):
                        tree=ET.fromstring(z.read(p))
                        for c in tree.findall('.//s:c',ns):
                            value=c.findtext('s:v',default='',namespaces=ns)
                            typ=c.get('t'); formula=c.findtext('s:f',namespaces=ns)
                            if typ=='s' and value: value=shared[int(value)]
                            if typ=='inlineStr': value=''.join(t.text or '' for t in c.findall('.//s:t',ns))
                            if formula is not None: value=dump({'formula':formula,'cached_value':value or None}); partial('formula not recalculated')
                            if value: add(f'{p}:{c.get("r")}',value)
                    if any(n.startswith(('xl/media/','xl/drawings/')) for n in names): partial('drawings/media not parsed')
                elif '[Content_Types].xml' in names and 'ppt/presentation.xml' in names:
                    for p in sorted((n for n in names if re.fullmatch(r'ppt/(slides/slide\d+|notesSlides/notesSlide\d+)\.xml',n)), key=lambda n:(n.split('/')[1],int(re.search(r'(\d+)\.xml$',n).group(1)))):
                        tree=ET.fromstring(z.read(p)); ns={'a':'http://schemas.openxmlformats.org/drawingml/2006/main'}
                        add(p,'\n'.join(t.text or '' for t in tree.findall('.//a:t',ns)))
                    if any(n.startswith('ppt/media/') for n in names): partial('embedded media needs separate extraction')
                else:
                    for x in entries:
                        if not x.is_dir(): rec['children'].append(extract(x.filename,z.read(x),depth+1))
        elif b.startswith(b'\x89PNG\r\n\x1a\n') or b.startswith(b'\xff\xd8\xff'):
            from PIL import Image
            im=Image.open(io.BytesIO(b)); w,h=im.size
            if w*h>12_000_000: blocked('pixel budget'); return rec
            if not shutil.which('tesseract'): blocked('OCR engine absent'); return rec
            with tempfile.TemporaryDirectory() as d:
                p=Path(d)/'image.png'; im.save(p)
                text=subprocess.run(['tesseract',str(p),'stdout','-l','eng+por','--psm','6'],capture_output=True,text=True,timeout=25,check=True).stdout
                add('image:1',text.strip(),'OCR'); partial('OCR is probabilistic; non-text visual semantics not covered')
        elif len(b)>12 and b[4:8]==b'ftyp':
            if not shutil.which('ffmpeg'): blocked('ffmpeg absent'); return rec
            with tempfile.TemporaryDirectory() as d:
                p=Path(d)/'video.mp4'; p.write_bytes(b); frame=Path(d)/'frame.png'
                subprocess.run(['ffmpeg','-v','error','-nostdin','-threads','1','-i',str(p),'-frames:v','1',str(frame)],check=True,timeout=20,capture_output=True)
                child=extract('frame.png',frame.read_bytes(),depth+1); child['locator']='video:first_frame';rec['children'].append(child)
            partial('first frame only; no complete video coverage, audio transcription or scene understanding')
        elif ext=='.eml' and (b'\nFrom:' in b or b.startswith(b'From:') or b.startswith(b'Subject:')):
            msg=BytesParser(policy=policy.default).parsebytes(b)
            for h in ['Subject','From','To','Date','Message-ID']:
                if msg[h]: add('mail:header:'+h,str(msg[h]))
            for i,part in enumerate(msg.walk()):
                if part.is_multipart(): continue
                if part.get_filename(): rec['children'].append(extract(part.get_filename(),part.get_payload(decode=True) or b'',depth+1))
                elif part.get_content_type() in ('text/plain','text/html'):
                    txt=part.get_content();
                    if part.get_content_type()=='text/html':
                        parser=VisibleText();parser.feed(txt);txt='\n'.join(parser.parts)
                    add('mail:part:'+str(i),txt)
                else: partial('unsupported mail MIME part '+part.get_content_type())
        elif b.startswith(b'\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1'): blocked('OLE/MSG/legacy Office parser unavailable')
        elif ext in ('.txt','.log','.csv','.json','.yaml','.yml','.md','.html','.xml') and b'\0' not in b:
            txt=b.decode('utf-8-sig','strict')
            if ext=='.json': add('json:$',dump(json.loads(txt)))
            elif ext=='.csv':
                for i,row in enumerate(csv.reader(io.StringIO(txt)),1): add('csv:row:'+str(i),dump(row))
            elif ext in ('.yaml','.yml'):
                # Preserve literal text; don't execute tags or deserialize arbitrary YAML evidence.
                add('yaml:raw',txt)
            elif ext=='.html':
                parser=VisibleText();parser.feed(txt);add('html:visible', '\n'.join(parser.parts))
            else: add('text:1',txt)
        else: blocked('unsupported or ambiguous format')
    except Exception as e: blocked('parse failure: '+type(e).__name__)
    if any(c['state']!='EXTRACTED' for c in rec['children']) and rec['state']=='EXTRACTED': partial('child incomplete')
    if not rec['segments'] and not rec['children'] and rec['state']=='EXTRACTED': partial('no extracted content')
    return rec

def all_text(rec): return '\n'.join([x['text'] for x in rec['segments']]+[all_text(c) for c in rec['children']])

def make_fixtures():
    from PIL import Image,ImageDraw,ImageFont
    from reportlab.pdfgen import canvas
    from docx import Document
    from pptx import Presentation
    from pptx.util import Inches
    from artifact_tool import Workbook, SpreadsheetFile
    files={'note.txt':MARKER.encode(),'table.csv':('id,value\n0042,"'+MARKER+'"\n').encode(),'record.json':dump({'id':'0042','text':MARKER}).encode()}
    msg=EmailMessage();msg['Subject']='Synthetic incident';msg['From']='test@example.invalid';msg['To']='squad@example.invalid';msg.set_content(MARKER);msg.add_attachment(b'INNER EVIDENCE 777',maintype='text',subtype='plain',filename='inner.txt');files['mail.eml']=msg.as_bytes()
    im=Image.new('RGB',(950,180),'white');font=ImageFont.truetype('/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf',48);ImageDraw.Draw(im).text((28,55),MARKER,fill='black',font=font);buf=io.BytesIO();im.save(buf,format='PNG');files['screenshot.png']=buf.getvalue()
    buf=io.BytesIO();c=canvas.Canvas(buf);c.drawString(60,760,MARKER);c.save();files['document.pdf']=buf.getvalue()
    doc=Document();doc.add_paragraph(MARKER);buf=io.BytesIO();doc.save(buf);files['document.docx']=buf.getvalue()
    prs=Presentation();slide=prs.slides.add_slide(prs.slide_layouts[6]);slide.shapes.add_textbox(Inches(1),Inches(1),Inches(8),Inches(1)).text=MARKER;buf=io.BytesIO();prs.save(buf);files['presentation.pptx']=buf.getvalue()
    with tempfile.TemporaryDirectory() as d:
        p=Path(d)/'sheet.xlsx';w=Workbook.create();sheet=w.worksheets.add('Fixture');sheet.get_range('A1:B2').values=[['id','value'],['0042',MARKER]];SpreadsheetFile.export_xlsx(w).save(str(p));files['sheet.xlsx']=p.read_bytes()
        p2=Path(d)/'frame.png';p2.write_bytes(files['screenshot.png']);v=Path(d)/'sample.mp4'
        subprocess.run(['ffmpeg','-v','error','-nostdin','-loop','1','-i',str(p2),'-t','1','-vf','scale=950:180','-pix_fmt','yuv420p','-threads','1',str(v)],check=True,timeout=30,capture_output=True);files['sample.mp4']=v.read_bytes()
    buf=io.BytesIO();
    with zipfile.ZipFile(buf,'w') as z: z.writestr('nested.txt',MARKER)
    files['archive.zip']=buf.getvalue()
    return files

# Intentionally fictional service contract, NOT a clone of actual ServiceNow schemas.
CASES=[
 {'id':'inc-a','number':'INC0001','subject':'Retorno com falha transitória','entity':'CLIENTE-TESTE-01','assignment_group':'CNAB-LAB','state':'open','journal':[{'id':'j1','kind':'work_notes','text':'Erro temporário reportado'},{'id':'j2','kind':'comments','text':'Cliente solicita confirmação'}],'files':['note.txt','mail.eml','screenshot.png','sample.mp4']},
 {'id':'inc-b','number':'INC0002','subject':'Reincidência na integração','entity':'CLIENTE-TESTE-01','assignment_group':'CNAB-LAB','state':'open','journal':[{'id':'j3','kind':'work_notes','text':'Novo processamento após caso anterior'}],'files':['document.pdf','sheet.xlsx','presentation.pptx','document.docx']},
 {'id':'inc-c','number':'INC0003','subject':'Solicitação de confirmação','entity':'CLIENTE-TESTE-02','assignment_group':'CNAB-LAB','state':'open','journal':[{'id':'j4','kind':'comments','text':'Verificar fluxo completo'}],'files':['table.csv','record.json','archive.zip']},
 {'id':'inc-d','number':'INC0004','subject':'Ocorrência fora da retenção','entity':'CLIENTE-TESTE-03','assignment_group':'CNAB-LAB','state':'open','journal':[],'files':[]},
 {'id':'inc-e','number':'INC0005','subject':'Erro interno pendente','entity':'CLIENTE-TESTE-04','assignment_group':'CNAB-LAB','state':'open','journal':[{'id':'j5','kind':'work_notes','text':'Falha no processamento'}],'files':[]},
 {'id':'other','number':'INC9999','subject':'Outro domínio','entity':'CLIENTE-TESTE-99','assignment_group':'OUTRA-LAB','state':'open','journal':[],'files':[]}
]
EVENTS={
 'inc-a':[('08:00','entrada','ACCEPTED',''),('08:02','cnab','ERROR','TEMP_TIMEOUT'),('08:03','cnab','RETRY','TEMP_TIMEOUT'),('08:05','retorno','DELIVERED','')],
 'inc-b':[('09:00','entrada','ACCEPTED',''),('09:02','integracao','REJECTED','UPSTREAM_INVALID'),('09:03','cnab','REJECTED_AS_EXPECTED','UPSTREAM_INVALID')],
 'inc-c':[('10:00','entrada','ACCEPTED',''),('10:01','cnab','PROCESSED',''),('10:02','retorno','DELIVERED','')],
 'inc-d':[],
 'inc-e':[('11:00','entrada','ACCEPTED',''),('11:01','cnab','ERROR','VALIDATION_BUG')]
}
OWNERS={'entrada':'CNAB-LAB','cnab':'CNAB-LAB','retorno':'CNAB-LAB','integracao':'UPSTREAM-LAB'}

def public(c): return {k:v for k,v in c.items() if k not in ('journal','files')}
def safe(s): return html.escape(str(s),quote=True)
def start_server(files):
    class H(BaseHTTPRequestHandler):
        def log_message(self,*a): pass
        def respond(self,status,body,typ='application/json',extra=None):
            if not isinstance(body,bytes): body=body.encode()
            self.send_response(status);self.send_header('Content-Type',typ);self.send_header('Content-Length',str(len(body)));self.send_header('Cache-Control','no-store')
            for k,v in (extra or {}).items(): self.send_header(k,v)
            self.end_headers();self.wfile.write(body)
        def do_POST(self): self.respond(405,'{"error":"read-only fixture"}')
        def do_PATCH(self): self.do_POST()
        def do_GET(self):
            u=urlparse(self.path);q=parse_qs(u.query);parts=u.path.strip('/').split('/');group=q.get('group',['CNAB-LAB'])[0]
            if u.path in ('/api/incidents','/incidents'):
                if group!='CNAB-LAB': return self.respond(403,'{"error":"scope denied"}')
                rows=[c for c in CASES if c['assignment_group']==group];off=int(q.get('offset',['0'])[0]);lim=2;items=rows[off:off+lim];n=off+lim if off+lim<len(rows) else None
                if u.path.startswith('/api'): return self.respond(200,dump({'items':[public(c) for c in items],'next_offset':n}))
                links=''.join(f'<li><a class="incident" href="/incident/{c["id"]}">{safe(c["number"])}</a></li>' for c in items)
                more=f'<a rel="next" href="/incidents?group={quote(group)}&amp;offset={n}">Next</a>' if n is not None else ''
                return self.respond(200,'<h1>Synthetic incident list</h1><ul>'+links+'</ul>'+more,'text/html; charset=utf-8')
            if len(parts)>=2 and parts[-1] in {c['id'] for c in CASES}:
                c=next(c for c in CASES if c['id']==parts[-1])
                if c['assignment_group']!='CNAB-LAB': return self.respond(403,'{"error":"scope denied"}')
                if u.path.startswith('/api/incident/'): return self.respond(200,dump(public(c)))
                if u.path.startswith('/api/journal/'): return self.respond(200,dump(c['journal']))
                if u.path.startswith('/api/attachments/'): return self.respond(200,dump([{'name':n,'path':f'/attachment/{c["id"]}/{quote(n)}'} for n in c['files']]))
                if u.path.startswith('/incident/'):
                    fields=''.join(f'<dt>{safe(k)}</dt><dd data-field="{safe(k)}">{safe(v)}</dd>' for k,v in public(c).items())
                    journals=''.join(f'<li data-id="{j["id"]}" data-kind="{j["kind"]}">{safe(j["text"])}</li>' for j in c['journal'])
                    attachments=''.join(f'<li><a class="attachment" href="/attachment/{c["id"]}/{quote(n)}" download="{safe(n)}">{safe(n)}</a></li>' for n in c['files'])
                    return self.respond(200,f'<h1>Case {safe(c["number"])}</h1><dl>{fields}</dl><h2>Journal</h2><ul id="journal">{journals}</ul><h2>Attachments</h2><ul>{attachments}</ul>','text/html; charset=utf-8')
            if len(parts)==3 and parts[0]=='attachment':
                c=next((c for c in CASES if c['id']==parts[1]),None);name=parts[2]
                if c and c['assignment_group']=='CNAB-LAB' and name in c['files']: return self.respond(200,files[name],'application/octet-stream',{'Content-Disposition':f'attachment; filename="{name}"'})
                return self.respond(403,'{"error":"scope denied"}')
            self.respond(404,'{"error":"not found"}')
    server=ThreadingHTTPServer(('127.0.0.1',0),H);threading.Thread(target=server.serve_forever,daemon=True).start();return server,f'http://127.0.0.1:{server.server_port}'

def fetch(base,path):
    assert path.startswith('/') and not path.startswith('//')
    with urlopen(base+path,timeout=10) as r: return r.read()
def collect_api(base):
    out=[];off=0;pages=0
    while off is not None:
        page=json.loads(fetch(base,f'/api/incidents?group=CNAB-LAB&offset={off}'));pages+=1
        for item in page['items']:
            cid=item['id'];full=json.loads(fetch(base,'/api/incident/'+cid));journals=json.loads(fetch(base,'/api/journal/'+cid));atts=json.loads(fetch(base,'/api/attachments/'+cid));out.append({'fields':full,'journal':journals,'attachments':[{'name':a['name'],'sha256':sha(fetch(base,a['path']))} for a in atts]})
        off=page['next_offset']
        if pages>10: raise RuntimeError('pagination budget')
    return out,pages

def collect_browser(files):
    """Offline DOM inventory only, independent of HTTP collection. No attempt to bypass network policy."""
    from playwright.sync_api import sync_playwright
    records=[c for c in CASES if c['assignment_group']=='CNAB-LAB']
    payload=[{**c,'attachments':[{'name':n,'content':base64.b64encode(files[n]).decode()} for n in c['files']]} for c in records]
    # Data is synthetic and encoded separately from HTML to avoid markup/script injection.
    encoded=base64.b64encode(dump(payload).encode()).decode()
    fixture='''<!doctype html><html lang="en"><meta charset="utf-8"><h1>Synthetic incidents — offline</h1><div id="listing"></div><button id="next">Next</button><section id="detail"></section><script>
const data=JSON.parse(new TextDecoder().decode(Uint8Array.from(atob('__PAYLOAD__'),c=>c.charCodeAt(0))));let offset=0;const make=(tag,text)=>{const el=document.createElement(tag);el.textContent=text;return el};function render(){const list=document.querySelector('#listing');list.replaceChildren();data.slice(offset,offset+2).forEach(c=>{const b=make('button',c.number);b.className='incident';b.dataset.id=c.id;b.onclick=()=>show(c);list.append(b)});document.querySelector('#next').hidden=offset+2>=data.length}function show(c){const d=document.querySelector('#detail');d.replaceChildren();d.dataset.id=c.id;const fields=make('dl','');for(const [k,v] of Object.entries(c)){if(['journal','files','attachments'].includes(k))continue;fields.append(make('dt',k));const el=make('dd',v);el.dataset.field=k;fields.append(el)}d.append(fields);const ul=make('ul','');ul.id='journal';c.journal.forEach(j=>{const el=make('li',j.text);el.dataset.id=j.id;el.dataset.kind=j.kind;ul.append(el)});d.append(ul);c.attachments.forEach(a=>{const b=make('button',a.name);b.className='attachment';b.onclick=()=>{const bytes=Uint8Array.from(atob(a.content),c=>c.charCodeAt(0));const url=URL.createObjectURL(new Blob([bytes]));const l=document.createElement('a');l.href=url;l.download=a.name;l.click();setTimeout(()=>URL.revokeObjectURL(url),1000)};d.append(b)})}document.querySelector('#next').onclick=()=>{offset+=2;render()};render();</script></html>'''.replace('__PAYLOAD__',encoded)
    out=[];pages=0
    with sync_playwright() as p:
        browser=p.chromium.launch(executable_path=shutil.which('chromium'),headless=True,args=['--no-sandbox']);context=browser.new_context(accept_downloads=True)
        # Entire fixture is offline. Reject network requests rather than changing browser policy.
        context.route('http**/*',lambda route: route.abort())
        page=context.new_page();page.set_content(fixture)
        while True:
            pages+=1
            for button in page.locator('.incident').all():
                button.click()
                fields={e.get_attribute('data-field'):e.inner_text() for e in page.locator('[data-field]').all()}
                journal=[{'id':e.get_attribute('data-id'),'kind':e.get_attribute('data-kind'),'text':e.inner_text()} for e in page.locator('#journal li').all()]
                atts=[]
                for a in page.locator('.attachment').all():
                    name=a.inner_text()
                    # Offline DOM inventory only: browser download event blocked in this runtime.
                    atts.append({'name':name})
                out.append({'fields':fields,'journal':journal,'attachments':atts})
            n=page.locator('#next')
            if not n.is_visible():break
            n.click()
            if pages>10:raise RuntimeError('pagination budget')
        browser.close()
    return out,pages

def assess(cid):
    """Known synthetic state rules only, no inference about real CNAB."""
    timeline=[{'evidence_id':f'{cid}-E{i+1:02}','time':x[0],'component':x[1],'status':x[2],'signature':x[3],'owner':OWNERS[x[1]]} for i,x in enumerate(EVENTS[cid])]
    statuses={x['status'] for x in timeline};signatures=sorted({x['signature'] for x in timeline if x['signature']});owner=None
    if 'DELIVERED' in statuses and 'ERROR' in statuses: verdict='RECUPERADO';evidence=[x['evidence_id'] for x in timeline if x['status'] in ('ERROR','DELIVERED')]
    elif 'DELIVERED' in statuses: verdict='SUCESSO_COMPROVADO';evidence=[x['evidence_id'] for x in timeline]
    elif 'REJECTED_AS_EXPECTED' in statuses and any(x['owner']=='UPSTREAM-LAB' and x['status']=='REJECTED' for x in timeline): verdict='DEPENDENCIA_EXTERNA_COMPROVADA_NA_FIXTURE';owner='UPSTREAM-LAB';evidence=[x['evidence_id'] for x in timeline if x['status'] in ('REJECTED','REJECTED_AS_EXPECTED')]
    elif 'ERROR' in statuses: verdict='ERRO_INTERNO_OBSERVADO';owner='CNAB-LAB';evidence=[x['evidence_id'] for x in timeline if x['status']=='ERROR']
    else: verdict='INCONCLUSIVO';evidence=[]
    return {'verdict':verdict,'evidence_ids':evidence,'owner_candidate':owner,'signatures':signatures,'timeline':timeline,'coverage':{'source':'synthetic log fixture','missing':['historical logs unavailable'] if cid=='inc-d' else [],'scope':'synthetic only'},'action':'DRAFT_ONLY'}

def persistence(records,extracted):
    db=OUT/'cases.sqlite';
    if db.exists():db.unlink()
    conn=sqlite3.connect(db);conn.executescript('''CREATE TABLE cases(id TEXT PRIMARY KEY, incident TEXT UNIQUE, entity TEXT); CREATE TABLE runs(id TEXT PRIMARY KEY, case_id TEXT, request_key TEXT UNIQUE, report TEXT, FOREIGN KEY(case_id) REFERENCES cases(id)); CREATE TABLE events(seq INTEGER PRIMARY KEY AUTOINCREMENT, run_id TEXT, stage TEXT, created_at TEXT);''')
    reports=[]
    for i,row in enumerate(records,1):
        f=row['fields'];cid=f['id'];case_id=f'CT-LAB-{i:04}';run_id=case_id+'-R01';key=sha(dump([cid,'snapshot-v1']).encode())
        conn.execute('INSERT INTO cases VALUES(?,?,?)',(case_id,cid,f['entity']));report=assess(cid);prior=conn.execute('SELECT c.id,r.report FROM cases c JOIN runs r ON r.case_id=c.id WHERE c.entity=? AND c.id<>?',(f['entity'],case_id)).fetchall()
        report.update({'case_id':case_id,'run_id':run_id,'incident':f['number'],'entity':f['entity'],'prior_cases':[{'case_id':p,'matching_signatures':sorted(set(report['signatures'])&set(json.loads(q)['signatures'])),'is_proof':False} for p,q in prior],'incident_fields':f,'journal':row['journal'],'attachments':[extracted[a['name']] for a in row['attachments']]})
        for stage in ['QUEUED','COLLECTING','NORMALIZING','CORRELATING','REVIEW_REQUIRED']:conn.execute('INSERT INTO events(run_id,stage,created_at) VALUES(?,?,?)',(run_id,stage,now()))
        conn.execute('INSERT INTO runs VALUES(?,?,?,?)',(run_id,case_id,key,dump(report)));reports.append(report)
    conn.commit();before=conn.execute('SELECT count(*) FROM runs').fetchone()[0]
    conn.execute('INSERT OR IGNORE INTO runs SELECT * FROM runs LIMIT 1');conn.commit();after=conn.execute('SELECT count(*) FROM runs').fetchone()[0]
    events=conn.execute('SELECT run_id,stage,created_at FROM events ORDER BY seq').fetchall();conn.close();return reports,events,before==after

def safe_draft(report):
    v=report['verdict'];allowed={'SUCESSO_COMPROVADO':'Fluxo concluído nas evidências disponíveis.','RECUPERADO':'Foi observada falha temporária seguida de conclusão.','DEPENDENCIA_EXTERNA_COMPROVADA_NA_FIXTURE':'O fluxo analisado apresentou rejeição na fronteira de integração.','ERRO_INTERNO_OBSERVADO':'Foi observada falha no componente sob análise.','INCONCLUSIVO':'Não foi possível concluir com as evidências disponíveis.'}
    return {'case_id':report['case_id'],'visibility':'customer_draft','text':allowed[v],'evidence_ids':report['evidence_ids'],'routing_candidate':report['owner_candidate'],'write_authorized':False,'status':'REVIEW_REQUIRED'}

def dashboard(reports,events):
    labels={'RECUPERADO':'Recuperado','SUCESSO_COMPROVADO':'Sucesso comprovado','DEPENDENCIA_EXTERNA_COMPROVADA_NA_FIXTURE':'Dependência externa (fixture)','INCONCLUSIVO':'Inconclusivo','ERRO_INTERNO_OBSERVADO':'Erro interno observado'}
    colors={'RECUPERADO':'#fbbf24','SUCESSO_COMPROVADO':'#4ade80','DEPENDENCIA_EXTERNA_COMPROVADA_NA_FIXTURE':'#93c5fd','INCONCLUSIVO':'#d1d5db','ERRO_INTERNO_OBSERVADO':'#f87171'}
    cards=[]
    for r in reports:
        timeline=''.join(f'<li><span>{safe(e["time"])}</span><b>{safe(e["component"])}</b><span>{safe(e["status"])}</span></li>' for e in r['timeline']) or '<li>Sem eventos recuperados; retenção simulada insuficiente.</li>'
        cards.append(f'<article><div class="meta">{safe(r["case_id"])} · {safe(r["incident"])}</div><h2>{safe(labels[r["verdict"]])}</h2><p style="color:{colors[r["verdict"]]}">Revisão necessária · {len(r["timeline"])} evidências de log</p><details><summary>Timeline e histórico</summary><ul>{timeline}</ul><p>Casos anteriores: {safe(", ".join(x["case_id"] for x in r["prior_cases"]) or "Nenhum")}</p><p>{safe(safe_draft(r)["text"])}</p></details></article>')
    (OUT/'dashboard.html').write_text('''<!doctype html><html lang="pt-BR"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>CNABTrace · Laboratório</title><style>body{background:#0d0d0d;color:#fff;font:15px system-ui;margin:0}main{max-width:1080px;margin:auto;padding:24px}header{border-bottom:1px solid #444;padding-bottom:16px}h1{font-size:32px;letter-spacing:-1px;margin:0}h1 span{color:#ff792e}p,.meta{color:#b3b3b3;line-height:1.5}.grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,290px),1fr));gap:16px;margin-top:20px}article{border:1px solid #454545;padding:18px;border-radius:12px;min-width:0}h2{font-size:19px;overflow-wrap:anywhere}summary{cursor:pointer;color:#adc3ff}summary:focus-visible{outline:2px solid #fff}ul{list-style:none;padding:0}li{display:flex;gap:8px;flex-wrap:wrap;padding:8px 0;border-top:1px solid #444;font-size:12px}.kpis{display:flex;gap:20px;flex-wrap:wrap}.kpis b{font-size:24px;color:#ff792e}small{color:#b3b3b3}</style><main><header><small>AMBIENTE SINTÉTICO · SEM CONEXÃO CORPORATIVA</small><h1>CNAB<span>Trace</span></h1><p>Investigações · evidências · histórico</p></header><section class="kpis"><p><b>__CASES__</b> casos</p><p><b>__REVIEW__</b> aguardando revisão</p><p><b>__INCONCLUSIVE__</b> inconclusivos</p></section><section class="grid">'''+''.join(cards)+'''</section><p>Snapshot local dos casos. Sem publicação, sem escrita no ServiceNow, sem atualização em tempo real.</p></main></html>''')
    path=OUT/"dashboard.html"
    text=path.read_text().replace("__CASES__",str(len(reports))).replace("__REVIEW__",str(sum(safe_draft(r)["status"]=="REVIEW_REQUIRED" for r in reports))).replace("__INCONCLUSIVE__",str(sum(r["verdict"]=="INCONCLUSIVO" for r in reports)))
    path.write_text(text)

def run(regenerate=False):
    OUT.mkdir(exist_ok=True)
    fixture_dir=ROOT/"fixtures"
    if regenerate:
        files=make_fixtures()
        fixture_dir.mkdir(exist_ok=True)
        for name,blob in files.items():(fixture_dir/name).write_bytes(blob)
    else:
        files={p.name:p.read_bytes() for p in sorted(fixture_dir.iterdir()) if p.is_file()}
        if not files:raise RuntimeError("Missing packaged synthetic fixtures")
    checks=[]
    (OUT/'fixtures').mkdir(exist_ok=True)
    for n,b in files.items():(OUT/'fixtures'/n).write_bytes(b)
    def test(name,condition):checks.append({'name':name,'passed':bool(condition)});print(('PASS' if condition else 'FAIL')+' '+name,flush=True)
    extracted={n:extract(n,b) for n,b in files.items()}
    for n,e in extracted.items():test('extract '+n,MARKER in all_text(e) and e['state']!='BLOCKED')
    test('email nested attachment','INNER EVIDENCE 777' in all_text(extracted['mail.eml']));test('video marked partial',extracted['sample.mp4']['state']=='PARTIAL');test('OCR marked partial',extracted['screenshot.png']['state']=='PARTIAL')
    buf=io.BytesIO();
    with zipfile.ZipFile(buf,'w') as z:z.writestr('../escape.txt','malicious synthetic')
    test('archive traversal blocked',extract('bad.zip',buf.getvalue())['state']=='BLOCKED');test('unsupported binary blocked',extract('file.msg',b'\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1unknown')['state']=='BLOCKED');test('size limit',extract('too.txt',b'x'*(MAX_BYTES+1))['state']=='BLOCKED');test('invalid JSON blocked',extract('bad.json',b'{')['state']=='BLOCKED');test('spoofed extension detected',extract('fake.txt',files['document.pdf'])['segments'][0]['locator']=='page:1')
    server,base=start_server(files)
    try:
        t=time.perf_counter();api,ap=collect_api(base);api_s=time.perf_counter()-t;t=time.perf_counter();browser,bp=collect_browser(files);browser_s=time.perf_counter()-t
        test('HTTP API vs offline browser fields/journal/attachment names equal', [{**r,'attachments':[{'name':a['name']} for a in r['attachments']]} for r in api]==browser);test('pagination API/browser',ap==bp==3);test('squad scope',len(api)==5 and all(x['fields']['assignment_group']=='CNAB-LAB' for x in api));test('all API attachment hashes equal fixture originals',sum(len(x['attachments']) for x in api)==len(files) and all(a['sha256']==sha(files[a['name']]) for row in api for a in row['attachments']));test('journal visibility/type preserved',sum(len(x['journal']) for x in api)==5 and {j['kind'] for x in api for j in x['journal']}=={'work_notes','comments'})
        try:fetch(base,'/api/incident/other');denied=False
        except Exception as e:denied=getattr(e,'code',None)==403
        test('scope denied API',denied)
        try:fetch(base,'/api/incidents?group=OUTRA-LAB');denied_list=False
        except Exception as e:denied_list=getattr(e,'code',None)==403
        test('other group list denied',denied_list)
        from urllib.request import Request
        try:urlopen(Request(base+'/api/incident/inc-a',data=b'{}',method='PATCH'));blocked=False
        except Exception as e:blocked=getattr(e,'code',None)==405
        test('write blocked fixture',blocked)
    finally:server.shutdown();server.server_close()
    reports,events,idem=persistence(api,extracted)
    expected=['RECUPERADO','DEPENDENCIA_EXTERNA_COMPROVADA_NA_FIXTURE','SUCESSO_COMPROVADO','INCONCLUSIVO','ERRO_INTERNO_OBSERVADO']
    for r,e in zip(reports,expected):test('synthetic outcome '+r['incident'],r['verdict']==e)
    test('historical case same entity but not proof',reports[1]['prior_cases'][0]['case_id']==reports[0]['case_id'] and not reports[1]['prior_cases'][0]['is_proof'] and not reports[1]['prior_cases'][0]['matching_signatures']);test('missing logs not success',reports[3]['verdict']=='INCONCLUSIVO' and reports[3]['coverage']['missing']);test('evidence references valid',all(set(r['evidence_ids'])<={x['evidence_id'] for x in r['timeline']} for r in reports));test('idempotent duplicate run insert',idem);test('all customer outputs drafts',all(not safe_draft(r)['write_authorized'] for r in reports));test('events persisted',len(events)==25)
    for r in reports:
        directory=OUT/'dossiers'/r['case_id'];write_json(directory/'case.json',r);write_json(directory/'draft.json',safe_draft(r));(directory/'timeline.jsonl').write_text(''.join(dump(e)+'\n' for e in r['timeline']))
    write_json(OUT/'api.json',api);write_json(OUT/'browser.json',browser);write_json(OUT/'extractions.json',extracted);write_json(OUT/'run_events.json',events);dashboard(reports,events)
    from playwright.sync_api import sync_playwright
    with sync_playwright() as p:
        b=p.chromium.launch(executable_path=shutil.which('chromium'),headless=True,args=['--no-sandbox']);page=b.new_page(viewport={'width':1280,'height':900});page.set_content((OUT/'dashboard.html').read_text());test('dashboard 5 case cards',page.locator('article').count()==5);page.locator('summary').first.click();test('dashboard detail opens',page.locator('details').first.get_attribute('open') is not None);page.screenshot(path=str(OUT/'dashboard.png'),full_page=True);page.set_viewport_size({'width':375,'height':812});test('mobile no horizontal overflow',page.evaluate('document.documentElement.scrollWidth <= innerWidth'));page.screenshot(path=str(OUT/'dashboard-mobile.png'),full_page=True);b.close()
    result={'mode':'SYNTHETIC','passed':sum(x['passed'] for x in checks),'total':len(checks),'checks':checks,'collection':{'api_seconds':round(api_s,4),'offline_browser_seconds':round(browser_s,4),'pages_each':ap,'incidents':len(api),'attachments':len(files),'journal_entries':sum(len(x['journal']) for x in api)},'limitations':['HTTP loopback fixture and offline DOM inventory only; live browser HTTP and browser downloads blocked/unavailable. Not actual ServiceNow API/ACL/UI','No real AWS, Datadog, Git, Brain, ServiceNow or LLM calls','OCR/video partial; MSG, old Office, audio ASR and complex files untested/unsupported','Base case demo uses local SQLite snapshots; separate async_lab.py tests checkpointed local workers. No authenticated UI or live web deployment','One timing observation across non-equivalent transport modes; not a performance comparison or benchmark']};write_json(OUT/'results.json',result);print(dump({k:v for k,v in result.items() if k!='checks'}));return 0 if all(x['passed'] for x in checks) else 1

if __name__=='__main__':
    a=argparse.ArgumentParser();sub=a.add_subparsers(dest='cmd',required=True);st=sub.add_parser('selftest');st.add_argument('--regenerate',action='store_true');ex=sub.add_parser('extract');ex.add_argument('file');args=a.parse_args()
    if args.cmd=='selftest':raise SystemExit(run(args.regenerate))
    p=Path(args.file);
    if not p.is_file() or p.stat().st_size>MAX_BYTES:raise SystemExit('Unsupported path or size limit')
    print(json.dumps(extract(p.name,p.read_bytes()),ensure_ascii=False,indent=2))
