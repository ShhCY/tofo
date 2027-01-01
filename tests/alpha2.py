"""Acceptance on isolated LAN HTTPS instances and real Chromium/WebCrypto."""
from network import Node
import os,tempfile,time
from pathlib import Path
from playwright.sync_api import sync_playwright,expect
from PIL import Image
PASS='user-password-test-234'
shots=Path(os.environ.get('TOFO_SHOTS','/tmp/a2shots'))
shots.mkdir(exist_ok=True)
def screenshot(p,name):
    p.screenshot(path=str(shots/(name+'.png')))
def click(p,s):
    p.get_by_role('button',name=s,exact=True).first.click()
def api(p,op,data=None,expectstatus=200):
    url=p.url.split('#')[0]+'api/'+op
    r=p.request.get(url) if data is None else p.request.post(url,headers={'X-Tofo':'1'},data=data)
    assert r.status==expectstatus,(op,r.status,r.text()[:160])
    if r.ok and 'json' in r.headers.get('content-type',''):return r.json()
def profile(p):return api(p,'account-profile')
def create(p,name):
    p.locator(".auth").wait_for()
    if not p.get_by_placeholder("昵称").count():click(p,"创建账号")
    p.get_by_placeholder('昵称').fill(name)
    p.get_by_placeholder('账号密码或本机密码',exact=False).fill(PASS)
    p.get_by_placeholder('确认密码').fill(PASS)
    with p.expect_download() as event:p.locator('.auth .primary').click()
    p.locator('aside .switcher').wait_for()
    return event.value
def page(browser,url):
    p=browser.new_page(ignore_https_errors=True)
    p.set_default_timeout(10000)
    p.on('pageerror',lambda e:print('page error',e))
    p.goto(url)
    return p
def enter(p,name):
    p.locator('.auth button').filter(has_text=name+' ·').first.click()
    p.locator('.auth input[type=password]').fill(PASS)
    p.locator('.auth .primary').click()
    p.locator('.switcher').wait_for()
def owner(p):
    click(p,'账号')
    p.locator('.auth').wait_for()
def member_access(host,member,sid,who,resource):
    def edit(op,**args):return api(host,'account-'+op,dict(Space=sid,**args))
    edit('associate',Resource=resource,Mode='read')
    edit('approve-member',Member=who)
    api(member,'account-switch',{'Space':sid})
    assert [i['Name'] for i in api(member,'list')]==['Photos']
    for op in ['upload','delete','move','mkdir']:api(member,op+'?path=Photos/a.txt',{},403)
    edit('authorize',Resource=resource,Member=who,Mode='upload')
    api(member,'upload?path=Photos/a.txt',b'changed',400)
    api(member,'upload?path=Photos/new.txt',b'new')
    for op in ['delete','move','mkdir','restore']:api(member,op+'?path=Photos/a.txt',{},403)
    edit('authorize',Resource=resource,Member=who,Mode='deny')
    for op in ['file','thumb','scan','poster','compat','list']:api(member,op+'?path=Photos/a.txt',expectstatus=403)
    assert api(member,'trash')==[]
    edit('authorize',Resource=resource,Member=who,Mode='write')
    api(member,'mkdir?path=Photos/folder',{})
    api(member,'move?path=Photos/a.txt&to=Secret/stolen',{},400)
    edit('authorize',Resource=resource,Member=who,Mode='')
    assert not api(member,'info')['Writable']
    print('A6 read, upload only, deny, write, inheritance and move boundary OK')
with tempfile.TemporaryDirectory() as tmp,sync_playwright() as pw:
    dirs=[]
    for name in ['Photos','Secret']:
        d=Path(tmp)/name;d.mkdir();dirs.append(dict(Alias=name,Dir=str(d)))
        (d/'a.txt').write_text('original')
        Image.new('RGB',(220,160),'orange').save(d/'photo.png')
    n=Node(tmp,'OnePlus',dirs)
    try:
        browser=pw.chromium.launch(executable_path=os.getenv('CHROMIUM','/usr/bin/chromium'),args=['--no-sandbox'])
        h=page(browser,n.url+'&page=access')
        g=page(browser,n.addr)
        click(g,'请求访问')
        code=g.locator('.digits').inner_text()
        h.get_by_text(code,exact=True).wait_for()
        screenshot(h,'A1-approval')
        click(h,'拒绝')
        api(g,'list',expectstatus=401)
        click(g,'请求访问')
        h.get_by_text(g.locator('.digits').inner_text(),exact=True).wait_for()
        h.get_by_text('Photos',exact=True).click()
        click(h,'允许访问')
        g.locator('aside').wait_for()
        assert [x['Name'] for x in api(g,'list')]==['Photos']
        api(g,'upload?path=Photos/abc',b'123',403)
        api(g,'account-profile',expectstatus=401)
        click(h,'断开连接')
        expect(h.get_by_text('断开连接')).to_have_count(0)
        api(g,'file?path=Photos/a.txt',expectstatus=401)
        print('A1 guest reject, accept subset, read only and disconnect OK')
        owner(h);cred=create(h,'Shh')
        me=profile(h)['Me']['Account']
        click(h,'空间管理');click(h,'＋ 创建空间')
        h.get_by_placeholder('空间名称').fill('Family')
        click(h,'创建')
        h.get_by_text('邀请成员',exact=True).wait_for()
        sid=profile(h)['Me']['Space']
        resource=profile(h)['Resources'][0]['ID']
        click(h,'资源')
        click(h,'＋ 添加')
        h.get_by_label('资源权限').first.wait_for()
        h.get_by_label('资源权限').first.select_option('read')
        h.wait_for_timeout(300)
        screenshot(h,'A6-resources')
        click(h,'成员')
        h.get_by_text('邀请成员',exact=True).click()
        click(h,'生成邀请')
        link=h.locator('input[readonly]').input_value()
        screenshot(h,'A5-invite')
        g.goto(link);g.reload()
        g.get_by_text('加入 Family',exact=True).wait_for()
        create(g,'Lucy')
        who=profile(g)['Me']['Account']
        assert who!=me
        api(g,'list',expectstatus=403)
        api(g,'account-join',{'Code':link},400)
        member_access(h,g,sid,who,resource)
        assert (Path(tmp)/'Photos/a.txt').read_text()=='original'
        api(h,'account-create',{'Name':'Private'})
        second=profile(h)['Me']['Space']
        api(h,'account-invite-member',dict(Space=second,Member=who))
        secondLink=profile(h)['Rooms'][second]['Invite']
        api(h,'account-join',{'Code':secondLink},400)
        api(g,'account-join',{'Code':secondLink})
        api(g,'list',expectstatus=403)
        api(h,'account-associate',dict(Space=second,Resource=resource,Mode='write'))
        assert api(g,'info')['Writable']
        api(g,'account-switch',{'Space':sid})
        assert not api(g,'info')['Writable']
        api(g,'account-join',{'Code':secondLink},400)
        print('A5 both orders, pending, wrong recipient, single use, A6 two spaces OK')
        click(g,'切换账号')
        click(g,'使用其他账号')
        click(g,'使用账号凭证登录')
        g.locator('.auth input[type=file]').set_input_files(cred.path())
        g.locator('.auth input[type=password]').fill(PASS)
        g.locator('.auth .primary').click()
        g.locator('aside .switcher').wait_for()
        assert profile(g)['Me']['Account']==me
        assert len(api(g,'list'))==2
        click(g,'退出登录');g.get_by_text('选择账号',exact=True).wait_for()
        screenshot(g,'A2-accounts')
        enter(g,'Lucy')
        assert profile(g)['Me']['Account']==who
        api(g,'account-switch',{'Space':sid})
        for op in ['thumb','file']:assert g.request.get(n.addr+'/api/'+op+'?path=Secret/photo.png').status>=400
        click(g,'退出登录')
        g.once('dialog',lambda d:d.accept())
        g.locator('.auth div').filter(has_text='Shh ·').first.get_by_text('移除此账号').click()
        assert g.locator('.auth button').filter(has_text='Shh ·').count()==0
        enter(g,'Lucy')
        assert profile(g)['Me']['Account']==who
        print('A2 multiple accounts, selection, removal and direct URL isolation OK')
    finally:n.stop()
