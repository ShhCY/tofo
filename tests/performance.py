"""Compare first and repeated library reads against the same temporary tree."""
from network import Node
import tempfile, time, statistics
from PIL import Image

with tempfile.TemporaryDirectory() as d:
    a,b=Node(d,"desktop"),Node(d,"mobile")
    try:
        a.pair(b)
        for folder in range(40):
            directory=b.root/"Pictures"/"Albums"/str(folder)
            directory.mkdir(parents=True)
            for n in range(100):
                (directory/f"photo-{n}.jpg").touch()
        Image.new("RGB",(2200,1400),"gold").save(b.root/"cover.jpg")
        for op,args,count in [
            ("list",{"path":"Pictures/Albums/1"},10),
            ("scan",{"kind":"photo","mode":"folders"},6),
            ("thumb",{"path":"cover.jpg"},6)
        ]:
            runs=[]
            for _ in range(count):
                start=time.perf_counter()
                result=a.api(op,node=b.id,**args)
                runs.append((time.perf_counter()-start)*1000)
            print(op,"rows or bytes",len(result),"first %.1f ms, warm median %.1f ms"%(runs[0],statistics.median(runs[1:])))
    finally:
        a.stop()
        b.stop()
