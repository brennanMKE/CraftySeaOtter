import json,subprocess,sys,tempfile,pathlib
b=sys.argv[1]; T=pathlib.Path(tempfile.mkdtemp()); R=json.loads(subprocess.run([sys.executable,str(pathlib.Path(__file__).parent/'feeds_r1.py'),'feeds',b],capture_output=True).stdout)
def J(t):
    p=T/'f'; p.write_bytes(t if isinstance(t,bytes) else t.encode()); return json.loads(subprocess.run([b,str(p)],capture_output=True,timeout=30).stdout)
def chk(n,f):
    try: R['hard_'+n]=bool(f())
    except Exception: R['hard_'+n]=False
def rss(i,pre='<?xml version="1.0"?>'): return pre+'<rss version="2.0"><channel><title>C</title><link>http://c</link><description>d</description><item><title>first</title><link>http://x/1</link></item>'+i+'</channel></rss>'
def two(t): return lambda:(lambda r:len(r)==2 and r[0]['title']=='first' and r[1]['link']=='http://x/2')(J(t))
I=lambda t='t',d='':f'<item><title>{t}</title><link>http://x/2</link>{d}</item>'
chk('bad_date',two(rss(I(d='<pubDate>yesterday</pubDate>'))))
chk('nbsp',two(rss(I('a&nbsp;b'))))
chk('bare_amp',two(rss(I('Q & A'))))
chk('leading_blank',two('\n\n'+rss(I())))
chk('bom',two(b'\xef\xbb\xbf'+rss(I()).encode()))
chk('latin1',lambda:J(rss(I('caf\xe9'),'<?xml version="1.0" encoding="ISO-8859-1"?>').encode('latin-1'))[1]['title']=='caf\xe9')
chk('windows1252',lambda:J(rss(I('it\u2019s'),'<?xml version="1.0" encoding="windows-1252"?>').encode('cp1252'))[1]['title']=='it\u2019s')
chk('guid_permalink',lambda:J(rss('<item><title>t</title><guid>http://x/9</guid></item>'))[1]['link']=='http://x/9')
chk('prefixed_atom',lambda:J('<?xml version="1.0"?><a:feed xmlns:a="http://www.w3.org/2005/Atom"><a:title>F</a:title><a:entry><a:title>T</a:title><a:link href="http://x/p"/><a:id>1</a:id></a:entry></a:feed>')[0]['link']=='http://x/p')
chk('xhtml_title',lambda:J('<?xml version="1.0"?><feed xmlns="http://www.w3.org/2005/Atom"><title>F</title><entry><title type="xhtml"><div xmlns="http://www.w3.org/1999/xhtml">Hi <b>there</b></div></title><link href="http://x/p"/><id>1</id></entry></feed>')[0]['title']=='Hi there')
chk('media_title_ignored',lambda:J('<?xml version="1.0"?><rss version="2.0" xmlns:media="http://search.yahoo.com/mrss/"><channel><title>C</title><item><title>Real</title><link>http://x/1</link><media:content url="http://x/i.jpg"><media:title>Image</media:title></media:content></item></channel></rss>')[0]['title']=='Real')
chk('json_no_id',lambda:J('{"version":"https://jsonfeed.org/version/1","title":"J","items":[{"title":"A","url":"http://x/1"}]}')[0]['title']=='A')
print(json.dumps(R))
