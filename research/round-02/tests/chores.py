# chores.py <binary> <1|2> [data dir to reuse]; phase 2 also runs the phase 1 checks
import json,os,socket,subprocess,sys,tempfile,time,urllib.request,urllib.error,http.cookiejar
from concurrent.futures import ThreadPoolExecutor
b=os.path.abspath(sys.argv[1]); ph=int(sys.argv[2]); old=sys.argv[3] if len(sys.argv)>3 else None
dd=tempfile.mkdtemp(); R={}; pr=None
s=socket.socket(); s.bind(('127.0.0.1',0)); port=s.getsockname()[1]; s.close()
def start(bin=b,d=None):
    global pr
    pr=subprocess.Popen([bin],env={**os.environ,'PORT':str(port),'DATA_DIR':d or dd},stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL,cwd=d or dd)
    for _ in range(100):
        try: socket.create_connection(('127.0.0.1',port),1).close(); return
        except OSError: time.sleep(.05)
def stop(): pr.terminate(); pr.wait(10)
class U:
    def __init__(s,tok=None): s.o=urllib.request.build_opener(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar())); s.t=tok
    def __call__(s,m,p,d=None):
        r=urllib.request.Request(f'http://127.0.0.1:{port}{p}',data=None if d is None else json.dumps(d).encode(),method=m,headers={'Content-Type':'application/json',**({'Authorization':'Bearer '+s.t} if s.t else {})})
        try:
            with s.o.open(r,timeout=20) as x: c,y=x.status,x.read()
        except urllib.error.HTTPError as e: c,y=e.code,e.read()
        try: y=json.loads(y)
        except Exception: pass
        return c,y
def chk(n,f):
    try: R[n]=bool(f())
    except Exception as e: R[n]=False
def base():
    a,c,x,n=U(),U(),U(),U(); S={}
    chk('signup',lambda:a('POST','/api/signup',{'name':'ann','password':'pass-ann-1'})[0]==201)
    c('POST','/api/signup',{'name':'cat','password':'pass-cat-1'}); x('POST','/api/signup',{'name':'xav','password':'pass-xav-1'})
    chk('taken',lambda:U()('POST','/api/signup',{'name':'ann','password':'other-pass1'})[0]==409)
    chk('bad_login',lambda:U()('POST','/api/login',{'name':'ann','password':'nope'})[0]==401)
    def hh():
        k,h=a('POST','/api/households',{'name':'Home'}); S.update(h); return k==201 and h['invite']
    chk('household',hh); H=f"/api/households/{S.get('id')}"
    chk('join',lambda:c('POST','/api/join',{'invite':S['invite']})[0]==200)
    chk('bad_invite',lambda:400<=c('POST','/api/join',{'invite':'zzz'})[0]<500)
    def add(t,d,e=0,w='',u=a): return u('POST',H+'/chores',{'title':t,'due':d,'every_days':e,'assignee':w})
    chk('add',lambda:(lambda r:r[0]==201 and r[1]['title']=='Bins' and r[1]['due']=='2026-01-31' and r[1]['every_days']==7 and r[1]['assignee']=='cat')(add('Bins','2026-01-31',7,'cat')))
    add('Early','2026-01-02'); lst=lambda u=a:u('GET',H+'/chores')[1]
    chk('sorted',lambda:[q['title'] for q in lst()]==['Early','Bins'])
    chk('bad_date',lambda:add('x','2026-02-30')[0] in(400,422))
    chk('bad_assignee',lambda:add('x','2026-02-01',0,'xav')[0] in(400,404,422))
    chk('negative_repeat',lambda:add('x','2026-02-01',-3)[0] in(400,422))
    chk('empty_title',lambda:add('','2026-02-01')[0] in(400,422))
    ids=lambda:{q['title']:q['id'] for q in lst()}
    chk('done_repeat',lambda:c('POST',f"/api/chores/{ids()['Bins']}/done",{'date':'2026-02-25'})[0]==200 and [q['due'] for q in lst() if q['title']=='Bins']==['2026-03-04'])
    chk('done_once',lambda:a('POST',f"/api/chores/{ids()['Early']}/done",{'date':'2026-01-03'})[0]==200 and 'Early' not in ids())
    chk('history',lambda:[(q['title'],q['by'],q['date']) for q in a('GET',H+'/history')[1]]==[('Bins','cat','2026-02-25'),('Early','ann','2026-01-03')])
    chk('signed_out_401',lambda:n('GET',H+'/chores')[0]==401 and n('POST','/api/households',{'name':'x'})[0]==401)
    chk('outsider_404',lambda:x('GET',H+'/chores')[0]==x('GET',H+'/history')[0]==404 and x('POST',H+'/chores',{'title':'h','due':'2026-01-01','every_days':0,'assignee':''})[0]==404 and x('POST',f"/api/chores/{ids()['Bins']}/done",{'date':'2026-01-01'})[0]==404)
    def par():
        with ThreadPoolExecutor(16) as e: rs=list(e.map(lambda i:add(f'P{i}','2027-01-01')[0],range(40)))
        return rs==[201]*40 and sum(q['title'].startswith('P') for q in lst())==40
    chk('concurrent',par)
    def pw():
        for r,_,f in os.walk(dd):
            for g in f:
                if b'pass-ann-1' in open(os.path.join(r,g),'rb').read(): return False
        return a('GET',H+'/chores')[0]==200
    chk('password_not_stored',pw)
    def rs():
        k=len(lst()); stop(); start(); u=U(); return u('POST','/api/login',{'name':'ann','password':'pass-ann-1'})[0]==200 and len(lst(u))==k==41
    chk('restart',rs)
    chk('page',lambda:b'<' in urllib.request.urlopen(f'http://127.0.0.1:{port}/').read())
    def lo():
        u=U(); u('POST','/api/login',{'name':'cat','password':'pass-cat-1'}); return u('GET',H+'/chores')[0]==200 and u('POST','/api/logout')[0]==204 and u('GET',H+'/chores')[0]==401
    chk('logout',lo)
    return H
start(); H=base()
if ph==2:
    a,c,x=U(),U(),U()
    for u,k in((a,'ann'),(c,'cat'),(x,'xav')): u('POST','/api/login',{'name':k,'password':f'pass-{k}-1'})
    T={}
    def tk():
        k,t=a('POST','/api/tokens',{'label':'cli'}); T.update(t); return k==201 and len(t['token'])>=20
    chk('token_create',tk); t=U(T.get('token') or 'none')
    chk('token_works',lambda:t('GET',H+'/chores')[0]==200 and t('POST',H+'/chores',{'title':'ByTok','due':'2026-05-01','every_days':0,'assignee':''})[0]==201)
    chk('token_list_hides',lambda:(lambda r:len(r)==1 and r[0]['label']=='cli' and T['token'] not in json.dumps(r))(a('GET','/api/tokens')[1]))
    chk('token_cannot_manage',lambda:t('POST','/api/tokens',{'label':'z'})[0]==t('GET','/api/tokens')[0]==t('DELETE',f"/api/tokens/{T['id']}")[0]==403)
    chk('bad_token_401',lambda:U('nonsense')('GET',H+'/chores')[0]==401)
    chk('token_other_user',lambda:c('DELETE',f"/api/tokens/{T['id']}")[0]==404 and t('GET',H+'/chores')[0]==200)
    def th():
        for r,_,f in os.walk(dd):
            for g in f:
                if T['token'].encode() in open(os.path.join(r,g),'rb').read(): return False
        return True
    chk('token_hashed',th)
    ch=lambda:{q['title']:q for q in a('GET',H+'/chores')[1]}
    chk('patch',lambda:(lambda r:r[0]==200 and r[1]['title']=='Bins2' and r[1]['due']=='2026-03-04' and r[1]['assignee']=='cat')(c('PATCH',f"/api/chores/{ch()['Bins']['id']}",{'title':'Bins2'})))
    chk('patch_clear_assignee',lambda:c('PATCH',f"/api/chores/{ch()['P1']['id']}",{'assignee':'cat'})[1]['assignee']=='cat' and c('PATCH',f"/api/chores/{ch()['P1']['id']}",{'assignee':''})[1]['assignee']=='')
    chk('patch_invalid',lambda:a('PATCH',f"/api/chores/{ch()['P2']['id']}",{'due':'2026-02-30'})[0] in(400,422) and a('PATCH',f"/api/chores/{ch()['P2']['id']}",{'title':''})[0] in(400,422) and a('PATCH',f"/api/chores/{ch()['P2']['id']}",{'assignee':'xav'})[0] in(400,404,422))
    chk('patch_outsider',lambda:x('PATCH',f"/api/chores/{ch()['P2']['id']}",{'title':'h'})[0]==404 and x('DELETE',f"/api/chores/{ch()['P2']['id']}")[0]==404 and x('GET',H+'/activity')[0]==404)
    chk('delete_keeps_history',lambda:a('DELETE',f"/api/chores/{ch()['Bins2']['id']}")[0]==204 and 'Bins2' not in ch() and any(q['title'] in('Bins','Bins2') for q in a('GET',H+'/history')[1]))
    def act():
        r=a('GET',H+'/activity')[1]; k=[q['action'] for q in r]
        return set(k)=={'household_created','member_joined','chore_added','chore_done','chore_edited','chore_deleted'} and k[0]=='chore_deleted' and k[-1]=='household_created' and any(q['by']=='cat' and q['action']=='member_joined' for q in r)
    chk('activity',act)
    def lv():
        c('PATCH',f"/api/chores/{ch()['P3']['id']}",{'assignee':'cat'}); return c('POST',H+'/leave')[0]==204 and c('GET',H+'/chores')[0]==404 and ch()['P3']['assignee']==''
    chk('leave',lv)
    chk('revoke',lambda:a('DELETE',f"/api/tokens/{T['id']}")[0]==204 and t('GET',H+'/chores')[0]==401)
    if old:  # data written by the phase 1 binary
        stop(); d=tempfile.mkdtemp(); start(os.path.abspath(old),d); u=U(); u('POST','/api/signup',{'name':'old','password':'pass-old-1'}); h=u('POST','/api/households',{'name':'O'})[1]
        u('POST',f"/api/households/{h['id']}/chores",{'title':'Keep','due':'2026-01-01','every_days':3,'assignee':'old'}); stop(); start(b,d)
        def mig():
            v=U(); return v('POST','/api/login',{'name':'old','password':'pass-old-1'})[0]==200 and [q['title'] for q in v('GET',f"/api/households/{h['id']}/chores")[1]]==['Keep']
        chk('old_data_loads',mig)
pr.kill(); print(json.dumps(R))
