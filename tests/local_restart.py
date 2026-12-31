"""The same browser tab recovers after a complete local core restart."""
import os
from pathlib import Path
import subprocess
import sys
import tempfile
from playwright.sync_api import sync_playwright, expect

with tempfile.TemporaryDirectory() as tmp:
    share = Path(tmp)/'手机 🚢'
    share.mkdir()
    (share/'test.md').write_text('hello')

    def start():
        proc = subprocess.Popen([sys.argv[1],'-bind','127.0.0.1','-home',tmp+'/cfg','-dir',str(share)],
                                stdout=subprocess.PIPE,text=True)
        headers = dict(proc.stdout.readline().strip().split(' ',1) for _ in range(4))
        assert headers['LOCAL'].startswith('http://127.0.0.1:8444/#owner=')
        assert headers['LAN'] == 'https://127.0.0.1:8443'
        return proc, headers

    proc, first = start()
    try:
        with sync_playwright() as pw:
            browser = pw.chromium.launch(executable_path=os.getenv('CHROMIUM','/usr/bin/chromium'),
                                         args=['--no-sandbox'])
            page = browser.new_page()
            page.set_default_timeout(12000)
            page.goto(first['LOCAL'])
            page.locator('nav').get_by_text('文档',exact=True).click()
            page.locator('.album').first.click()
            page.get_by_text('test.md',exact=True).wait_for()
            preserve = page.url
            proc.terminate()
            proc.wait()
            page.get_by_role('status').filter(has_text='正在重连').wait_for()
            (share/'恢复.md').write_text('ok')
            proc, second = start()
            assert first['ID']==second['ID'] and first['READ']!=second['READ']
            page.get_by_text('恢复.md',exact=True).wait_for()
            assert page.url==preserve
            expect(page.get_by_role('heading',name='文档',exact=True)).to_be_visible()
            browser.close()
            print('Local restart: 8443/8444, rotated guest secret, session and document page recovered')
    finally:
        proc.terminate()
        proc.wait()
