"""Run against a freshly built local executable, using only loopback and temp dirs."""
import http.cookiejar
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.parse
import urllib.request


class Node:
    def __init__(self, folder, name, mounts=None):
        self.root = Path(folder) / name
        self.root.mkdir()
        self.process = subprocess.Popen(
            [sys.argv[1], '-bind', '127.0.0.1', '-port', '0', *(['-dir', str(self.root)] if mounts is None else ['-mounts', json.dumps(mounts)]),
             '-name', name, '-home', str(self.root)+'-private'],
            stdout=subprocess.PIPE, text=True)
        data = dict(self.process.stdout.readline().strip().split(' ', 1) for _ in range(4))
        self.guest = data['READ']
        self.url = data['LOCAL']
        self.addr = data['LAN']
        self.id = data['ID']
        self.client = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))
        self.api('login', {'Secret': self.url.split('=')[1]})

    def stop(self):
        self.process.terminate()
        self.process.wait()

    def api(self, op, data=None, expect=200, headers=None, **query):
        body = data if data is None or isinstance(data, bytes) else json.dumps(data).encode()
        req = urllib.request.Request(self.url.split('#')[0]+'api/'+op+'?'+urllib.parse.urlencode(query),
                                      body, headers or {'X-Tofo': '1'})
        try:
            res = self.client.open(req, timeout=20)
        except urllib.error.HTTPError as e:
            assert e.code == expect, (op, e.code, e.read())
            return
        with res:
            assert res.status == expect, (op, res.status)
            return res.read() if op in ('file', 'thumb') else json.load(res)

    def pair(self, other):
        link = self.api('invite', {'Addr': self.addr})
        pair = {'Value': link, 'Addr': other.addr, 'Access': 'write'}
        other.api('pair', pair)
        other.api('pair', pair, expect=400)
        self.api('approve', {'ID': other.id, 'Access': 'write'})
        assert self.api('info', node=other.id)['Writable']


def exercise(a,b,c):
    a.pair(b)
    a.pair(c)
    b.pair(c)
    print('paired all three nodes and rejected invitation reuse')
    b.api('state', headers={'Origin': 'https://example.org'}, expect=403)
    b.api('list', path='../', expect=400)
    b.api('mkdir', {}, path='照片')
    a.api('upload', b'original', node=b.id, path='照片/a b.md')
    a.api('upload', b'overwrite', node=b.id, path='照片/a b.md', expect=400)
    a.api('move', {}, node=b.id, path='照片/a b.md', to='b.md')
    a.api('delete', {}, node=b.id, path='b.md')
    item = a.api('trash', node=b.id)[0]
    a.api('restore', {}, node=b.id, path=item['Path'])
    assert b.api('file',path='b.md') == b'original'
    b.api('publish', {}, path='b.md')
    ref = c.api('quick',node=b.id)[0]['Path']
    b.api('permission', {'ID': c.id, 'Access': 'quick'})
    c.api('list',node=b.id,expect=403)
    c.api('file',path='b.md',node=b.id,expect=403)
    assert c.api('file',path=ref,node=b.id)==b'original'
    b.api('withdraw', {},path=ref)
    c.api('file',path=ref,node=b.id,expect=404)
    b.api('drop',b'copy',path='copy.txt')
    b.api('permission', {'ID': c.id, 'Access': 'read'})
    c.api('delete', {},node=b.id,path='b.md',expect=403)
    assert c.api('file',node=b.id,path='b.md',headers={'Range':'bytes=2-4'},expect=206)==b'igi'
    key = b.api('grant',{},path='b.md',dest=b.id)
    b.api('copy',{},source=b.id,to='copy.md',ticket=key)
    for _ in range(50):
        if (b.root/'copy.md').exists(): break
        time.sleep(.05)
    assert (b.root/'copy.md').read_bytes()==b'original'
    print('access, quick reference, withdrawal, range, restore and conflict checks passed')
    data = os.urandom(24*1024*1024)
    (b.root/'video.mp4').write_bytes(data)
    key=a.api('grant',{},node=b.id,path='video.mp4',dest=c.id)
    a.api('copy',{},node=c.id,to='saved.mp4',source=b.id,ticket=key)
    a.stop()
    for _ in range(100):
        if (c.root/'saved.mp4').exists(): break
        time.sleep(.1)
    assert (c.root/'saved.mp4').read_bytes()==data
    assert c.api('file',node=b.id,path='b.md')==b'original'
    c.api('info',node=a.id,expect=502)
    b.api('remove',{'ID':c.id})
    c.api('quick',node=b.id,expect=403)
    print('direct 24 MiB transfer, initiator shutdown, surviving pair and revocation passed')


if __name__=='__main__':
    with tempfile.TemporaryDirectory() as d:
        nodes=[]
        try:
            for name in 'ABC':
                nodes.append(Node(d,name))
            exercise(*nodes)
        finally:
            for n in nodes: n.stop()
