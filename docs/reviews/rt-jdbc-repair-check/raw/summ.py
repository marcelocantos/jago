import json,sys,collections
c=collections.defaultdict(collections.Counter); fx=collections.Counter(); fxr=collections.Counter()
for l in open(sys.argv[1]):
    try: e=json.loads(l)
    except: continue
    a=e.get('Action'); 
    if a in('pass','fail','skip') and 'Test' in e:
        c[e['Package']][a]+=1
        t=e['Test']
        if t.startswith('TestFixtures/'):
            p=t.split('/')[1]; fx[(p,a)]+=1
    elif a in('pass','fail','skip'): c[e['Package']]['pkg-'+a]+=1
for p,v in sorted(c.items()): print(p,dict(v))
print({f"{k[0]}/ {k[1]}":v for k,v in sorted(fx.items())})
tot=collections.Counter()
for v in c.values(): tot.update(v)
print('total',dict(tot))
