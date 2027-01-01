from network import Node
from playwright.sync_api import sync_playwright
import tempfile, os
with tempfile.TemporaryDirectory() as tmp,sync_playwright() as pw:
    n=Node(tmp,'Probe')
    try:
        browser=pw.chromium.launch(executable_path=os.getenv('CHROMIUM','/usr/bin/chromium'),args=['--no-sandbox'])
        p=browser.new_page(ignore_https_errors=True)
        p.set_default_timeout(9000)
        link=n.api('receive',{})
        token=link.split('#send=')[1]
        for status in [200,403]:
            r=p.request.post(n.addr+'/api/deposit?path=test.txt',data=b'hello',headers={'X-Tofo':'1','X-Tofo-Deposit':token})
            assert r.status==status,r.status
        assert len(n.api('quick'))==1
        assert p.request.get(n.addr+'/api/quick').status==401
        probe=n.api('check-new',{'Mode':'2'})
        p.goto(probe['URL'])
        p.get_by_text("检测进行中",exact=True).wait_for()
        n.api("check-join",{"ID":probe["ID"]},expect=403)
        p.get_by_text("检测报告",exact=True).wait_for(timeout=140000)
        result=n.api('check-status',{'ID':probe['ID']})
        assert result['Finished'] and len(result['Samples'])==24 and min(result['Samples'])>0,result['Samples']
        print('One-shot deposit and 24/24 external checks passed')
    finally:n.stop()
