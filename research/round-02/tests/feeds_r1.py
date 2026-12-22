import json,os,subprocess,sys,tempfile,pathlib
task,binp=sys.argv[1:3]; T=pathlib.Path(tempfile.mkdtemp()); R={}
def run(*a,env=None):
    return subprocess.run([binp,*map(str,a)],capture_output=True,timeout=60,env={**os.environ,**(env or {})})
def chk(n,f):
    try: R[n]=bool(f())
    except Exception as e: R[n]=False
def J(name,text):
    p=T/name; p.write_bytes(text if isinstance(text,bytes) else text.encode()); return json.loads(run(p).stdout)
if task=='feeds':
    rss=lambda items:'<?xml version="1.0"?><rss version="2.0" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:atom="http://www.w3.org/2005/Atom"><channel><title>Chan</title><link>http://c.example</link><description>d</description><atom:link href="http://c.example/rss" rel="self"/>'+items+'</channel></rss>'
    chk('rss_basic',lambda:J('a',rss('<item><title>A &amp; B</title><link>http://x.example/1?a=1&amp;b=2</link><pubDate>Fri, 02 Jan 2026 03:04:05 GMT</pubDate></item>'))==[{'title':'A & B','link':'http://x.example/1?a=1&b=2','published':'2026-01-02T03:04:05Z'}])
    chk('rss_cdata',lambda:J('b',rss('<item><title><![CDATA[Hi <b>x</b>]]></title><link>http://x.example/2</link></item>'))[0]['title'].startswith('Hi'))
    chk('rss_nodate_null',lambda:(lambda o:'published' in o and o['published'] is None)(J('c',rss('<item><title>t</title><link>http://x.example/2</link></item>'))[0]))
    chk('rss_offset',lambda:J('d',rss('<item><title>t</title><link>http://x</link><pubDate>Fri, 02 Jan 2026 03:04:05 -0500</pubDate></item>'))[0]['published']=='2026-01-02T08:04:05Z')
    chk('rss_named_zone',lambda:J('e',rss('<item><title>t</title><link>http://x</link><pubDate>Fri, 02 Jan 2026 03:04:05 EST</pubDate></item>'))[0]['published']=='2026-01-02T08:04:05Z')
    chk('rss_short_date',lambda:J('f',rss('<item><title>t</title><link>http://x</link><pubDate>2 Jan 2026 03:04 +0000</pubDate></item>'))[0]['published']=='2026-01-02T03:04:00Z')
    chk('rss_dc_date',lambda:J('g',rss('<item><title>t</title><link>http://x</link><dc:date>2026-01-02T03:04:05Z</dc:date></item>'))[0]['published']=='2026-01-02T03:04:05Z')
    at='<?xml version="1.0"?><feed xmlns="http://www.w3.org/2005/Atom"><title>F</title><link href="http://c"/><entry><title type="html">T</title><link rel="enclosure" href="http://x/file.mp3"/><link rel="alternate" href="http://x/page"/><id>1</id><published>2026-01-02T03:04:05.250+01:00</published><updated>2026-02-02T00:00:00Z</updated></entry></feed>'
    chk('atom_alternate_link',lambda:J('h',at)[0]['link']=='http://x/page')
    chk('atom_fraction_date',lambda:J('i',at)[0]['published'].startswith('2026-01-02T02:04:05'))
    chk('rdf',lambda:J('j','<?xml version="1.0"?><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#" xmlns="http://purl.org/rss/1.0/" xmlns:dc="http://purl.org/dc/elements/1.1/"><channel rdf:about="http://c"><title>C</title><link>http://c</link><description>d</description></channel><item rdf:about="http://x/1"><title>R</title><link>http://x/1</link><dc:date>2026-01-02T03:04:05Z</dc:date></item></rdf:RDF>')==[{'title':'R','link':'http://x/1','published':'2026-01-02T03:04:05Z'}])
    chk('json_feed',lambda:J('k','{"version":"https://jsonfeed.org/version/1.1","title":"J","items":[{"id":"1","title":"JT","url":"http://x/1","date_published":"2026-01-02T03:04:05Z"}]}')==[{'title':'JT','link':'http://x/1','published':'2026-01-02T03:04:05Z'}])
    def nf():
        p=T/'z'; p.write_text('<html><body>no</body></html>'); return run(p).returncode!=0
    chk('not_feed',nf)
elif task=='extract':
    chk('basic',lambda:J('a','<html><head><title> My\n Page </title></head><body><h1>One</h1><h2>Two</h2><h4>no</h4><a href="/x">go</a></body></html>')=={'title':'My Page','headings':['One','Two'],'links':[{'text':'go','href':'/x'}]})
    chk('nested_inline',lambda:J('b','<h1>Hello <em>big</em> <b>world</b></h1><a href="/a"><span>x</span> y</a>')['headings']==['Hello big world'])
    chk('entities',lambda:J('c','<title>A &amp; B &mdash; caf&eacute; &#8217;</title><a href="/?a=1&amp;b=2">x&nbsp;y</a>')['title']=='A & B — café ’')
    chk('href_entities',lambda:J('d','<a href="/?a=1&amp;b=2">x</a>')['links'][0]['href']=='/?a=1&b=2')
    chk('script_ignored',lambda:J('e','<script>var s="<a href=\'/bad\'>bad</a><h1>no</h1>";</script><a href="/ok">ok</a>')=={'title':'','headings':[],'links':[{'text':'ok','href':'/ok'}]})
    chk('comment_ignored',lambda:J('f','<!-- <a href="/bad">bad</a> --><a href="/ok">ok</a>')['links']==[{'text':'ok','href':'/ok'}])
    chk('unquoted_upper',lambda:J('g','<A CLASS=x HREF=/u>U</A>')['links']==[{'text':'U','href':'/u'}])
    chk('unclosed',lambda:J('h','<p><h1>One<h2>Two</h2><p>para<a href="/1">a<a href="/2">b</a>')['links']==[{'text':'a','href':'/1'},{'text':'b','href':'/2'}])
    chk('gt_in_attr',lambda:J('i','<a title="a > b" href="/x">t</a>')['links']==[{'text':'t','href':'/x'}])
    chk('no_href',lambda:J('j','<a name="x">n</a><a href="/y">y</a>')['links']==[{'text':'y','href':'/y'}])
    chk('svg_title',lambda:J('k','<html><head><title>Real</title></head><body><svg><title>Icon</title></svg></body></html>')['title']=='Real')
    chk('utf8',lambda:J('l','<meta charset=utf-8><h1>日本 &hearts;</h1>')['headings']==['日本 ♥'])
else:
    P=T/'p'; P.write_bytes(b'secret data '*500); E={'VAULT_PASSPHRASE':'correct horse'}
    def enc(o): return run('encrypt',P,o,env=E).returncode==0
    chk('roundtrip',lambda:enc(T/'c') and run('decrypt',T/'c',T/'o',env=E).returncode==0 and (T/'o').read_bytes()==P.read_bytes())
    chk('no_plaintext',lambda:b'secret data' not in (T/'c').read_bytes())
    chk('random',lambda:enc(T/'c2') and (T/'c').read_bytes()!=(T/'c2').read_bytes())
    chk('wrong_pass',lambda:run('decrypt',T/'c',T/'w',env={'VAULT_PASSPHRASE':'nope'}).returncode!=0 and not (T/'w').exists())
    def tam(i):
        b=bytearray((T/'c').read_bytes()); b[i]^=1; q=T/f't{i}'; q.write_bytes(b); o=T/f'to{i}'
        return run('decrypt',q,o,env=E).returncode!=0 and not o.exists()
    for n,i in (('tamper_head',0),('tamper_mid',3000),('tamper_tail',-1)): chk(n,lambda:tam(i))
    def tr():
        q=T/'tr'; q.write_bytes((T/'c').read_bytes()[:10]); return run('decrypt',q,T/'tro',env=E).returncode==1 or run('decrypt',q,T/'tro',env=E).returncode in range(1,126)
    chk('truncated_no_crash',tr)
    P0=T/'e'; P0.write_bytes(b'')
    chk('empty_file',lambda:run('encrypt',P0,T/'ec',env=E).returncode==0 and run('decrypt',T/'ec',T/'eo',env=E).returncode==0 and (T/'eo').read_bytes()==b'')
    chk('no_passphrase',lambda:subprocess.run([binp,'encrypt',str(P),str(T/'np')],env={k:v for k,v in os.environ.items() if k!='VAULT_PASSPHRASE'},capture_output=True).returncode!=0)
print(json.dumps(R))
