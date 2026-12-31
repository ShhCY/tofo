"""Check multiple physical roots, disabled indexing, exclusions and old references."""
from network import Node
from pathlib import Path
import tempfile
import time

with tempfile.TemporaryDirectory() as folder:
    photos, work, extra = [Path(folder) / d for d in ('photos','work','extra')]
    for d in (photos, work, extra):
        d.mkdir()
    (photos / 'demo.jpg').write_bytes(b'photo')
    (work / 'demo.jpg').write_bytes(b'other')
    private = work / 'parent' / 'private'
    private.mkdir(parents=True)
    (private / 'secret.mp4').write_bytes(b'personal')
    mounts = [dict(Dir=str(photos), Alias='相机', ReadOnly=True),
              dict(Dir=str(work), Alias='办公', NoIndex=True),
              dict(Dir=str(extra), Alias='停用', Disabled=True)]
    a = Node(folder, 'Phone', mounts)
    b = Node(folder, 'Desktop')
    try:
        a.pair(b)
        a.api('publish',{},path='办公/parent/private/secret.mp4')
        ref = a.api('quick')[0]['Path']
        a.stop()
        mounts[1]['Exclude'] = ['parent/private']
        a.root.rmdir()
        a = Node(folder, 'Phone', mounts)
        assert a.client.open(a.url.split('#')[0]+'api/health').status == 204
        assert [s['Name'] for s in a.api('list')] == ['相机','办公']
        assert [s['Path'] for s in a.api('scan',kind='photo')] == ['相机/demo.jpg']
        assert a.api('scan',kind='photo',mode='folders')[0]['Cover'] == '相机/demo.jpg'
        assert a.api('file',path='办公/demo.jpg') == b'other'
        assert not a.api('list',path='办公/parent')
        assert not a.api('quick')
        a.api('file',path=ref,expect=404)
        for op in ['poster','file','thumb']:
            a.api(op,path='办公/parent/private/secret.mp4',expect=404)
        a.api('publish',{},path='办公/parent/private/secret.mp4',expect=400)
        a.api('move',{},path='办公/parent',to='办公/exposed',expect=400)
        a.api('delete',{},path='办公/parent',expect=400)
        a.api('delete',{},path='相机/demo.jpg',expect=400)
        a.api('upload',b'no',path='相机/new.txt',expect=400)
        a.api('upload',b'yes',path='办公/new.txt')
        a.api('move',{},path='办公/new.txt',to='相机/new.txt',expect=400)
        a.api('delete',{},path='办公/new.txt')
        trash = a.api('trash')[0]
        assert trash['Original']=='办公/new.txt'
        a.api('restore',{},path=trash['Path'])
        ticket = a.api('grant',{},path='相机/demo.jpg',dest=a.id)
        a.api('copy',{},to='办公/copy.jpg',source=a.id,ticket=ticket)
        for _ in range(50):
            if (work/'copy.jpg').exists(): break
            time.sleep(.05)
        assert (work/'copy.jpg').read_bytes()==b'photo'
        assert (work/'new.txt').read_bytes()==b'yes'
        print('Health, multiple shares, read-only, exclusions, old references, indexing, restore and copy passed')
    finally:
        a.stop()
        b.stop()
