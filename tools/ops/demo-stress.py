#!/usr/bin/env python3
"""Fills a RUNNING demo server (FAMLOGIC_DEMO=1) with the awkward things real families have, so layouts
can be checked: very long names and titles, unbroken strings, a long web address, and made-up profile photos
(drawn here, nothing real). Then run web/a11y/overflow-check.mjs against the same server.

  python3 tools/ops/demo-stress.py [http://localhost:8095]

Made-up people only (the Cedar demo family). Safe to run once per server start; the demo wipes itself on restart.
"""
import json, struct, sys, urllib.request, urllib.error, zlib

B = sys.argv[1] if len(sys.argv) > 1 else 'http://localhost:8095'


def png(w, h, fn):
    raw = b''.join(b'\x00' + bytes(c for x in range(w) for c in fn(x, y)) for y in range(h))

    def chunk(t, d):
        c = struct.pack('>I', len(d)) + t + d
        return c + struct.pack('>I', zlib.crc32(t + d) & 0xffffffff)

    return b'\x89PNG\r\n\x1a\n' + chunk(b'IHDR', struct.pack('>IIBBBBB', w, h, 8, 2, 0, 0, 0)) + chunk(b'IDAT', zlib.compress(raw)) + chunk(b'IEND', b'')


def wash(x, y):  # a colour wash with a pale disc: a stand-in face
    d = ((x - 128) ** 2 + (y - 110) ** 2) ** .5
    return (240, 225, 200) if d < 60 else (int(60 + x * 0.5), int(90 + y * 0.4), int(160 - x * 0.2))


PNG = png(256, 256, wash)


def call(m,p,body=None,tok=None,raw=None,ct='application/json'):
    data=raw if raw is not None else (json.dumps(body).encode() if body is not None else None)
    r=urllib.request.Request(B+p,data=data,method=m,headers={'content-type':ct,**({'authorization':'Bearer '+tok} if tok else {})})
    try:
        with urllib.request.urlopen(r) as x: return x.status,json.loads(x.read() or b'null')
    except urllib.error.HTTPError as e: return e.code,e.read().decode()[:200]
s,t=call('POST','/v1/session',{'username':'Jules','password':'demo-password-cedar','deviceName':'s','deviceKind':'web'}); T=t['token']
s,g=call('GET','/v1/groups',tok=T); G=g['groups'][0]['groupId']
n=[0]
def cid(): n[0]+=1; return f'stress-{n[0]}'
LONG='Marguerite-Alexandria-Featherstonehaugh-Smythe-Wolfeschlegelsteinhausenbergerdorff'
SENT='Grandma Marguerite Alexandria Featherstonehaugh-Smythe of Cedar Lane and the Old Mill House'
def ok(name,r): print(name,r[0], '' if r[0]<300 else r[1])
for t_ in [LONG, SENT+' and a very long task title that keeps going on and on to see how it wraps in lists tiles and the calendar']:
    ok('task',call('POST',f'/v1/groups/{G}/tasks',{'title':t_,'changeId':cid()},T))
png = PNG
for nm in [SENT,'Sir Barksalot the Third, Defender of the Cedar Lane Garden Gate']:
    s,pr=call('POST',f'/v1/groups/{G}/profiles',{'name':nm,'preferredName':LONG,'changeId':cid()},T); ok('profile',(s,pr))
    s,b=call('POST',f'/v1/groups/{G}/blobs?purpose=profile_photo&name=p.png',tok=T,raw=png,ct='application/octet-stream'); ok('blob',(s,b))
    if s<300: ok('photo',call('PUT',f'/v1/groups/{G}/profiles/{pr["id"]}/photo',{'baseRevision':pr['revision'],'blobId':b['id'],'changeId':cid()},T))
ok('feed',call('POST',f'/v1/groups/{G}/feed/posts',{'text':LONG*3+' https://example.invalid/'+LONG+'/'+LONG+' and then '+SENT,'changeId':cid()},T))
s,b=call('POST',f'/v1/groups/{G}/boards',{'audience':{'kind':'everyone'},'name':SENT[:78],'changeId':cid()},T); ok('board',(s,b))
ok('notice',call('POST',f'/v1/groups/{G}/boards/{b["id"]}/notices',{'title':(LONG+' '+SENT)[:118],'text':LONG*2,'changeId':cid()},T))
s,c=call('GET',f'/v1/groups/{G}/calendars',tok=T); cal=c['calendars'][0]['id']
ok('event',call('POST',f'/v1/groups/{G}/events',{'calendarId':cal,'title':SENT+' '+LONG,'start':'2026-12-23T09:00:00','end':'2026-12-23T10:00:00','zone':'UTC','changeId':cid()},T))
ok('contact',call('POST',f'/v1/groups/{G}/contacts',{'name':SENT,'changeId':cid()},T))
ok('recipe',call('POST',f'/v1/groups/{G}/recipes',{'title':(SENT+' '+LONG)[:118],'servings':4,'ingredients':[{'name':LONG,'amount':1,'unit':'cup'}],'steps':[SENT],'changeId':cid()},T))
