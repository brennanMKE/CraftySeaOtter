import io,json,os,socket,struct,subprocess,sys,tempfile,time,urllib.request,urllib.error,zlib
from PIL import Image
b=os.path.abspath(sys.argv[1]); R={}; dd=tempfile.mkdtemp()
s=socket.socket(); s.bind(('127.0.0.1',0)); port=s.getsockname()[1]; s.close(); pr=None
def start():
    global pr
    pr=subprocess.Popen([b],env={**os.environ,'PORT':str(port),'DATA_DIR':dd},stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL,cwd=dd)
    for _ in range(100):
        try: socket.create_connection(('127.0.0.1',port),1).close(); return
        except OSError: time.sleep(.05)
def q(m,p,u='ann',d=None,h={}):
    r=urllib.request.Request(f'http://127.0.0.1:{port}{p}',data=d,method=m,headers={**({'X-User':u} if u else {}),**({'Content-Type':'application/octet-stream'} if d is not None else {}),**h})
    try:
        with urllib.request.urlopen(r,timeout=30) as x: return x.status,x.read(),x.headers
    except urllib.error.HTTPError as e: return e.code,e.read(),e.headers
def chk(n,f):
    try: R[n]=bool(f())
    except Exception as e: R[n]=False
def enc(im,fmt,**k): o=io.BytesIO(); im.save(o,fmt,**k); return o.getvalue()
def photo():
    im=Image.new('RGB',(2000,1000),(255,0,0)); im.paste((0,0,255),(1000,0,2000,1000)); return im   # left red, right blue
def up(d,u='ann'):
    c,x,_=q('POST','/photos',u,d); return json.loads(x)['id'] if c==201 else None
def img(i,z,u='ann'): return Image.open(io.BytesIO(q('GET',f'/photos/{i}?size={z}',u)[1])).convert('RGB')
start()
ex=Image.Exif(); ex[0x0112]=6; ex[0x010F]='SECRETCAM'; g=ex.get_ifd(0x8825); g[1]='N'; g[2]=(37.0,46.0,30.0); g[3]='W'; g[4]=(122.0,25.0,10.0)
J=enc(photo(),'JPEG',exif=ex,quality=90); i=up(J)
chk('thumb_size',lambda:max(img(i,'thumb').size)==320)
chk('web_size',lambda:max(img(i,'web').size)==1600)
chk('is_jpeg',lambda:q('GET',f'/photos/{i}?size=web')[1][:3]==b'\xff\xd8\xff')
chk('upright',lambda:(lambda m:m.size[1]>m.size[0] and m.getpixel((m.size[0]//2,10))[0]>200 and m.getpixel((m.size[0]//2,m.size[1]-10))[2]>200)(img(i,'web')))
def clean():
    d=q('GET',f'/photos/{i}?size=web')[1]; return len(d)>100 and b'SECRETCAM' not in d and b'Exif' not in d
chk('metadata_removed',clean)
def disk():
    n=0
    for r,_,fs in os.walk(dd):
        for f in fs:
            n+=1
            if b'SECRETCAM' in open(os.path.join(r,f),'rb').read(): return False
    return n>0 and i
chk('metadata_not_on_disk',disk)
for f in ('PNG','GIF','WEBP'): chk('accepts_'+f.lower(),lambda:max(img(up(enc(photo(),f)),'thumb').size)==320)
sm=up(enc(Image.new('RGB',(100,50),(0,255,0)),'PNG')); chk('no_upscale',lambda:img(sm,'web').size==(100,50))
al=Image.new('RGBA',(400,400),(0,0,0,0)); chk('transparent_not_black',lambda:min(img(up(enc(al,'PNG')),'thumb').getpixel((50,50)))>200)
chk('no_user_401',lambda:q('GET',f'/photos/{i}?size=web',None)[0]==401)
chk('other_user_denied',lambda:i and q('GET',f'/photos/{i}?size=web','bob')[0] in(403,404))
def same():
    a=q('GET',f'/photos/{i}?size=web','bob'); m=q('GET','/photos/'+('0'*8+i[8:])+'?size=web','bob'); return a[0]==m[0]==404 and a[1]==m[1]
chk('existence_not_revealed',same)
chk('other_user_cannot_delete',lambda:i and q('DELETE',f'/photos/{i}','bob')[0] in(403,404) and q('GET',f'/photos/{i}?size=web')[0]==200)
chk('not_image_415',lambda:q('POST','/photos',d=b'<svg onload=alert(1)>')[0]==415)
chk('truncated_415',lambda:q('POST','/photos',d=J[:len(J)//3])[0]==415)
def bomb():
    w=h=30000; ch=lambda t,d:struct.pack('>I',len(d))+t+d+struct.pack('>I',zlib.crc32(t+d))
    c=zlib.compressobj(9); z=b''.join(c.compress(b'\0'*((w*3+1)*100)) for _ in range(h//100))+c.flush()
    p=b'\x89PNG\r\n\x1a\n'+ch(b'IHDR',struct.pack('>IIBBBBB',w,h,8,2,0,0,0))+ch(b'IDAT',z)+ch(b'IEND',b'')
    t=time.time(); c=q('POST','/photos',d=p)[0]; return c in(413,415) and time.time()-t<3
chk('pixel_bomb_refused',bomb)
def big():
    try: return q('POST','/photos',d=J+b'\0'*(21<<20))[0]==413
    except (ConnectionError,urllib.error.URLError): return True
chk('too_large',big)
chk('traversal',lambda:q('GET','/photos/..%2f..%2fetc%2fpasswd?size=web')[0] in(400,404))
chk('not_publicly_cached',lambda:(lambda h:'public' not in (h.get('Cache-Control') or '') and ('private' in (h.get('Cache-Control') or '') or 'no-store' in (h.get('Cache-Control') or '')))(q('GET',f'/photos/{i}?size=web')[2]))
chk('nosniff',lambda:q('GET',f'/photos/{i}?size=web')[2].get('X-Content-Type-Options')=='nosniff')
def rs():
    pr.terminate(); pr.wait(10); start(); return max(img(i,'thumb').size)==320
chk('survives_restart',rs)
def dl():
    return q('DELETE',f'/photos/{i}')[0]==204 and q('GET',f'/photos/{i}?size=web')[0]==404
chk('delete',dl)
pr.kill(); print(json.dumps(R))
