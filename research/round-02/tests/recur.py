import json,subprocess,sys,tempfile,pathlib
b=sys.argv[1]; T=pathlib.Path(tempfile.mkdtemp()); R={}
for c in json.load(open(pathlib.Path(__file__).parent/'recur.json')):
    p=T/(c['name']+'.ics'); p.write_bytes(c['ics'].encode())
    try: R[c['name']]=json.loads(subprocess.run([b,str(p),c['lo'],c['hi']],capture_output=True,timeout=20).stdout)==c['want']
    except Exception: R[c['name']]=False
print(json.dumps(R))
