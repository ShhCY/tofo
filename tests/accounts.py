"""Real WebCrypto, separate browser contexts, two resource roots and revocation."""
from network import Node
from pathlib import Path
from playwright.sync_api import sync_playwright
import os,tempfile

def call(p,op,data=None,expected=200):
    req=p.request
    url=p.url.split('#')[0]+'api/'+op
    r=req.get(url) if data is None else req.post(url,data=data,headers={'X-Tofo':'1'})
    assert r.status==expected,(op,r.status,r.text()[:120])
    if expected==200:return r.json()

def create(p,name,code=''):
    p.locator(".auth").wait_for()
    if not p.get_by_placeholder('昵称').count():p.get_by_role('button',name='创建账号',exact=True).click()
    p.get_by_placeholder('昵称').fill(name)
    p.get_by_placeholder('确认密码').fill('tofo-test-locked-19')
    p.get_by_placeholder('账号密码或本机密码',exact=False).fill('tofo-test-locked-19')
    if code:p.get_by_text('加入 Family',exact=True).wait_for()
    with p.expect_download() as event:p.locator('.settings .primary').click()
    p.locator('aside .switcher').wait_for()
    return event.value

with tempfile.TemporaryDirectory() as tmp,sync_playwright() as pw:
    a,b=Path(tmp)/'a',Path(tmp)/'b'
    for d in (a,b):d.mkdir();(d/'one.txt').write_text('Hello')
    n=Node(tmp,'Host',[dict(Dir=str(a),Alias='Open'),dict(Dir=str(b),Alias='Closed')])
    other=Node(tmp,'Remote',[dict(Dir=str(b),Alias='Remote')])
    n.pair(other)
    try:
        browser=pw.chromium.launch(executable_path=os.getenv('CHROMIUM','/usr/bin/chromium'),args=['--no-sandbox'])
        host=browser.new_page();guest=browser.new_page(ignore_https_errors=True)
        for p in (host,guest):
            p.set_default_timeout(16000)
            p.on('pageerror',lambda e:print(e))
            p.on('console',lambda m:print(m.text[:160]) if m.type=='error' else None)
        host.goto(n.url);host.locator('aside').wait_for()
        host.screenshot(path='/tmp/tofo-home.png')
        host.get_by_role('button',name='账号',exact=True).click()
        backup=create(host,'Shh')
        remote=browser.new_page()
        remote.set_default_timeout(16000)
        remote.goto(other.url)
        remote.get_by_role('button',name='账号',exact=True).click()
        remote.locator('.settings').get_by_text('使用账号凭证登录',exact=True).click()
        remote.locator('.settings input[type=file]').set_input_files(backup.path())
        remote.get_by_placeholder('账号密码或本机密码',exact=False).fill('tofo-test-locked-19')
        remote.locator('.settings .primary').click()
        remote.locator('aside .switcher').wait_for()
        assert call(host,'list?node='+other.id)[0]['Name']=='Remote'
        assert call(remote,'list?node='+n.id)[0]['Name']=='Open'
        n.api('list',node=other.id,expect=403)
        call(host,'account-create',{'Name':'Family'})
        admin=call(host,'account-profile')
        room=next(k for k in admin['Rooms'] if k!='personal')
        call(host,'account-invite-member',{'Space':room})
        code=call(host,'account-profile')['Rooms'][room]['Invite']
        guest.goto(n.addr+'/#join='+n.id+'.'+code);create(guest,'Lin',code)
        member=call(guest,'account-profile')['Me']['Account']
        call(guest,'account-invite-member',{'Space':room},403)
        call(guest,'file?path=Open/one.txt',expected=403)
        call(host,'account-approve-member',{'Space':room,'Member':member})
        call(guest,'account-switch',{'Space':room})
        call(host,'account-link',{'Space':room,'Member':other.id})
        call(remote,'account-import',{'Code':n.id+room})
        replica=call(remote,'account-profile')
        assert member in replica['Rooms'][room]['Members']
        assert replica['Rooms'][room]['Members'][member]['Grants']=={}
        grant=dict(Member=member,Space=room,Resource=admin['Resources'][0]['ID'],Mode='read')
        call(host,'account-authorize',grant)
        assert [x['Name'] for x in call(guest,'list')]==['Open']
        assert guest.request.get(n.addr+'/api/file?path=Open/one.txt').text()=='Hello'
        for op in ('file','thumb','poster','scan'):
            assert guest.request.get(n.addr+'/api/'+op+'?path=Closed/one.txt').status>=400
        call(guest,'delete?path=Open/one.txt',{},403)
        call(host,'account-authorize',{**grant,'Mode':'write'})
        call(guest,'mkdir?path=Open/new',{})
        assert (a/'new').is_dir()
        call(host,'account-pause',{'Space':room})
        call(guest,'file?path=Open/one.txt',expected=403)
        call(host,'account-remove-member',{'Space':room,'Member':member})
        call(guest,'account-profile',expected=401)
        call(remote,'account-import',{'Code':n.id+room})
        assert member not in call(remote,'account-profile')['Rooms'][room]['Members']
        print('account, node relay, recovery, space replication and revocation OK')
        call(host,"account-switch",{"Space":"personal"})
        host.reload();host.locator("aside .switcher").wait_for()
        terminal=browser.new_page(ignore_https_errors=True)
        terminal.set_default_timeout(16000)
        terminal.goto(n.addr)
        terminal.get_by_text("授权登录",exact=True).click()
        code=terminal.locator('.digits').inner_text()
        host.get_by_role('button',name='账号与安全').click()
        host.get_by_text('授权登录',exact=True).click()
        host.get_by_placeholder('6 位授权码').fill(code)
        host.get_by_placeholder("确认账号密码").fill("tofo-test-locked-19")
        host.once("dialog",lambda d:d.accept())
        host.get_by_text("确认授权",exact=True).click()
        terminal.get_by_text('已获授权，请设置本机密码').wait_for()
        call(host,'enroll-find',{'Code':code},400)
        terminal.locator('.settings input[type=password]').fill('secondary-local-19')
        terminal.locator('.settings .primary').click()
        terminal.locator('aside .switcher').wait_for()
        secondary=call(terminal,'account-profile')['Me']
        assert secondary['Account']==admin['Me']['Account']
        assert secondary['Terminal']!=admin['Me']['Terminal']
        call(host,'account-revoke',{'Terminal':secondary['Terminal']})
        call(terminal,'account-profile',expected=401)
        # Feed the exact rendered QR into the browser scanner using a virtual camera.
        qr=browser.new_page(ignore_https_errors=True)
        qr.set_default_timeout(14000)
        qr.goto(n.addr)
        qr.get_by_text('授权登录',exact=True).click()
        digits=qr.locator('.digits').inner_text()
        import base64
        svg=base64.b64encode(qr.locator('svg[height="156"]').screenshot()).decode()
        host.evaluate("""async svg=>{
            const img=new Image()
            img.src="data:image/png;base64,"+svg
            await img.decode()
            const canvas=document.createElement('canvas')
            canvas.width=canvas.height=420
            const ctx=canvas.getContext('2d')
            ctx.imageSmoothingEnabled=false
            const frame=()=>ctx.drawImage(img,0,0,420,420)
            frame();window.framesTimer=setInterval(frame,150)
            navigator.mediaDevices.getUserMedia=async()=>canvas.captureStream(10)
        }""",svg)
        host.get_by_role('button',name='扫码',exact=True).click()
        from playwright.sync_api import expect
        expect(host.get_by_placeholder("6 位授权码")).to_have_value(digits,timeout=12000)
        host.get_by_placeholder('确认账号密码').fill("tofo-test-locked-19")
        host.once("dialog",lambda d:d.accept())
        host.get_by_text("确认授权",exact=True).click()
        qr.get_by_text('已获授权，请设置本机密码').wait_for()
        qr.locator('.auth input[type=password]').fill("third-local-19")
        qr.locator('.auth .primary').click()
        qr.locator('aside .switcher').wait_for()
        assert call(qr,'account-profile')['Me']['Account']==admin['Me']['Account']
        assert call(qr,'list?node='+other.id)[0]['Name']=='Remote'
        print('A3 QR virtual camera via real scanner, A4 third-party browser OK')
        print('Independent terminal enrollment and revocation OK')
    finally:n.stop();other.stop()
