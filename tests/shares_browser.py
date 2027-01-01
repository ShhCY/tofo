"""Check per-folder actions and switching from file browsing to a media collection."""
import os
import tempfile
from pathlib import Path
from network import Node
from playwright.sync_api import sync_playwright, expect

with tempfile.TemporaryDirectory() as folder:
    p = Path(folder)
    photos = p / 'photos'
    work = p / 'work'
    photos.mkdir()
    work.mkdir()
    (photos / 'readme.md').write_text('# Read only')
    (work / 'private.md').write_text('not indexed')
    a = Node(folder, 'Desktop', [dict(Dir=str(photos), Alias='相机', ReadOnly=True),
                                 dict(Dir=str(work), Alias='办公', NoIndex=True)])
    try:
        with sync_playwright() as pw:
            browser = pw.chromium.launch(executable_path=os.getenv('CHROMIUM','/usr/bin/chromium'),args=['--no-sandbox'])
            page = browser.new_page()
            page.set_default_timeout(7000)
            page.goto(a.url)
            page.locator("aside nav").get_by_text("文件",exact=True).click()
            def click(text):
                page.get_by_text(text, exact=True).first.click()
            click('相机')
            page.get_by_text('readme.md',exact=True).wait_for()
            expect(page.get_by_title('新建文件夹')).to_have_count(0)
            page.get_by_title('更多操作').click()
            click('复制到节点…')
            click('开始复制')
            page.get_by_text('已完成',exact=True).first.wait_for()
            assert (work/'副本-readme.md').read_text() == '# Read only'
            page.locator('nav').get_by_text('文件', exact=True).click()
            click('办公')
            page.get_by_text('private.md',exact=True).wait_for()
            expect(page.get_by_title('新建文件夹')).to_be_visible()
            page.locator('nav').get_by_text('文档', exact=True).click()
            page.locator('.album').filter(has_text='相机').wait_for()
            expect(page.locator('.album')).to_have_count(1)
            browser.close()
            print('Browser: share navigation, read-only controls, writable copy destination and document grouping passed')
    finally:
        a.stop()
