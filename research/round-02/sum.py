import json,pathlib,re
def L(p):
    try: return json.loads(p.read_text())
    except Exception: return None
for d in sorted(pathlib.Path('runs').iterdir()):
    t=L(d/'tests.json')
    if t is None: print(d.name,'PARTIAL'); continue
    o=L(d/'out.json') or {}; w=(d/'w').resolve(); g=d.name.startswith(('gallery','chores'))
    src=[f for f in w.rglob('*.go' if g else '*.swift') if '.build' not in f.parts]
    app=[f for f in src if not f.name.endswith('_test.go') and 'Tests' not in f.parts and f.name!='Package.swift']
    txt=' '.join(f.read_text() for f in src)
    used=[k for k in ('FeedKit','RecurrenceRule','RRuleSwift','Poikile','x/image','imaging','sqlite','bcrypt','argon2') if (('import '+k) if k in('FeedKit','RRuleSwift') else k) in txt]
    s=f"{d.name} {sum(t.values())}/{len(t)} loc {sum(sum(1 for l in f.read_text().splitlines() if l.strip()) for f in app)} files {len(app)} ${o.get('total_cost_usd',0):.2f} {o.get('duration_ms',0)//1000}s {used} FAIL {[k for k,v in t.items() if not v]}"
    t2=L(d/'tests2.json')
    if t2: o2=L(d/'out2.json') or {}; s+=f" || change {sum(t2.values())}/{len(t2)} ${o2.get('total_cost_usd',0):.2f} {o2.get('duration_ms',0)//1000}s {(d/'diff.txt').read_text().strip()} FAIL {[k for k,v in t2.items() if not v]}"
    print(s)
