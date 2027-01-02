from playwright.sync_api import sync_playwright
import sys
url=sys.argv[1]
def page(suffix):
    p=browser.new_page(ignore_https_errors=True)
    p.set_default_timeout(9000)
    p.on('pageerror',lambda e:print('browser error',e))
    p.goto(url+suffix)
    return p
with sync_playwright() as w:
    browser=w.chromium.launch(executable_path='/usr/bin/chromium',args=['--no-sandbox'])
    p=page('/#bind='+sys.argv[2])
    try:
        p.get_by_placeholder('昵称').fill('Shh')
        p.get_by_placeholder('账号密码或本机密码',exact=False).fill('tofo-check-password')
        p.get_by_placeholder('确认密码').fill('tofo-check-password')
        with p.expect_download():p.locator('.auth .primary').click()
        p.locator('aside .switcher').wait_for()
        assert p.request.get(url+'/api/state').json()['Personal']
        print('account created and bound')
        p=page('/')
        p.get_by_text('请求访问',exact=True).click()
        p.locator('aside').wait_for()
        p.get_by_text('快传',exact=True).first.click()
        p.locator('input[type=file]').first.set_input_files(dict(name='test.txt',mimeType='text/plain',buffer=b'Tofo'))
        p.get_by_text('test.txt',exact=True).first.wait_for()
        print('approved guest uploaded via quick UI')
        p.get_by_text('退出登录',exact=True).click()
        p.get_by_text('请求访问',exact=True).wait_for()
    except Exception:
        print(p.locator('body').inner_text()[:450])
        raise
