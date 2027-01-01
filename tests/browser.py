"""Offline Chromium smoke tests. Requires ffmpeg, Pillow, reportlab and Playwright."""
from network import Node
from playwright.sync_api import sync_playwright, expect
from reportlab.pdfgen import canvas
from PIL import Image
from pathlib import Path
import tempfile,subprocess,os

def check(node):
    root=node.root
    Image.new('RGB',(300,200),'orange').save(root/'日落 1.png')
    Image.new('RGB',(600,300),'blue').save(root/'大海.png')
    (root/'笔记.md').write_text('# 来去\n\n![日落](日落%201.png)\n\n|标题|时间|\n|---|---|\n|测试|今天|\n\n<script>alert(1)</script>',encoding='utf8')
    pdf=canvas.Canvas(str(root/'book.pdf'))
    for i in range(2):
        pdf.drawString(120,640,'Tofo '+str(i));pdf.showPage()
    pdf.save()
    subprocess.run(['ffmpeg','-loglevel','error','-f','lavfi','-i','testsrc2=size=320x180:rate=15','-t','15','-c:v','libvpx','-threads','2',str(root/'短片.webm')],check=True)
    with sync_playwright() as pw:
        browser=pw.chromium.launch(executable_path=os.getenv('CHROMIUM','/usr/bin/chromium'),args=['--no-sandbox'])
        p=browser.new_page(viewport={'width':1280,'height':800})
        p.set_default_timeout(5000)
        p.on('pageerror',lambda err: print('PAGE ERROR',err))
        p.on('console',lambda c: print(c.type,c.text[:180]) if c.type in ['error','warning'] else None)
        p.goto(node.url)
        p.locator("aside nav").get_by_text("文件",exact=True).click()
        def wait(expr):
            for _ in range(50):
                if p.evaluate(expr):return
                p.wait_for_timeout(100)
            raise AssertionError(expr)
        def click(label):p.get_by_text(label,exact=True).first.click()
        def shot(label):
            if os.getenv('SHOTS'):p.screenshot(path='/tmp/'+label+'.png')
        p.locator('.entry').first.wait_for()
        assert p.locator('h1').inner_text()=='文件'
        shot('home')
        p.locator('aside .node').first.click()
        expect(p.locator('h1')).to_have_text('节点概览')
        click('浏览文件')
        p.locator('.row .entry').first.wait_for()
        assert p.locator("aside").get_by_title("添加节点").count()==0
        click('文档')
        p.locator('.album').first.click()
        p.get_by_text('笔记.md',exact=True).wait_for()
        assert p.locator('.entry').count()==2
        click('文件')
        click('快传')
        p.locator('.hero').wait_for()
        p.locator('input[type=file]').set_input_files(str(root/'日落 1.png'))
        click('日落 1.png')
        wait('document.querySelector(".lightbox img")?.naturalWidth===300')
        p.get_by_title('放大').click()
        p.get_by_text('150%').wait_for()
        p.keyboard.press('Escape')
        click('文件')
        click('笔记.md')
        p.locator('article table').wait_for()
        wait('document.querySelector("article img")?.naturalWidth===300')
        click('源码')
        p.locator('pre').wait_for()
        p.keyboard.press('Escape')
        click('book.pdf')
        p.get_by_text('1 / 2').wait_for()
        click('下一页')
        p.get_by_text('2 / 2').wait_for()
        p.keyboard.press('Escape')
        click('短片.webm')
        wait('document.querySelector("video")?.currentTime>0.15')
        p.locator('video').evaluate('v=>v.currentTime=12')
        wait('document.querySelector("video")?.currentTime>12.1')
        p.keyboard.press('Escape')
        click('相册')
        p.locator('.album').first.click()
        p.locator('.tiles img').first.wait_for()
        p.locator('.entry').first.click()
        img=p.locator('.lightbox img')
        before=img.get_attribute('src')
        p.get_by_title('下一张').click()
        expect(img).not_to_have_attribute('src',before)
        box=p.locator('.lightbox').bounding_box()
        x=box['x']+box['width']/2;y=box['y']+box['height']/2
        p.mouse.move(x,y);p.mouse.down();p.mouse.move(x+135,y,steps=12);p.mouse.up()
        expect(img).to_have_attribute('src',before)
        print("A10 pointer swipe changed the displayed image")
        p.keyboard.press('Escape')
        click('文件')
        p.locator('.row .entry').first.wait_for()
        p.set_viewport_size({'width':390,'height':830})
        shot('mobile')
        assert p.evaluate('document.body.scrollWidth<=390')
        p.get_by_title('菜单').click()
        click('节点管理')
        click('旧版节点连接')
        click('添加节点')
        click('生成邀请')
        p.locator('.modal svg[height="188"]').wait_for()
        shot('devices')
        assert p.evaluate('document.body.scrollWidth<=390')
        # The disposable HTTPS fixture uses an ephemeral, self-signed localhost certificate.
        guest=browser.new_page(ignore_https_errors=True)
        guest.set_default_timeout(5000)
        guest.goto(node.addr)
        guest.locator("summary").click()
        guest.get_by_placeholder('访问口令').fill(node.guest)
        guest.locator('details button').click()
        guest.locator('aside nav').get_by_text('文件',exact=True).click()
        guest.locator('.entry').first.wait_for()
        assert not guest.locator('.hero').count()
        assert guest.request.post(node.addr+'/api/delete?path=book.pdf',headers={'X-Tofo':'1'}).status==403
        assert guest.request.post(node.addr+'/api/invite',headers={'X-Tofo':'1'},data={}).status==403
        assert guest.request.get(node.addr+'/api/state').json()['Owner'] is False
        guest.get_by_role('button', name='文件', exact=True).click()
        guest.get_by_text('短片.webm',exact=True).click()
        guest.locator('video').wait_for()
        guest.wait_for_timeout(900)
        assert guest.locator('video').evaluate('v=>v.currentTime>0')
        print('TLS browser read-only login, video, management/write denial passed')
        browser.close()
        print('browser previews, media seek, quick upload, QR and responsive checks passed')
with tempfile.TemporaryDirectory() as d:
    n=Node(d,'书房电脑')
    try: check(n)
    finally: n.stop()
